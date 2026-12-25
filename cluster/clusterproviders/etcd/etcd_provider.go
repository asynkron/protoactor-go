// Package etcd provides an etcd-based cluster provider.
package etcd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asynkron/protoactor-go/cluster"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// Provider uses etcd for cluster membership discovery.
type Provider struct {
	leaseID       clientv3.LeaseID
	cluster       *cluster.Cluster
	baseKey       string
	clusterName   string
	registered    bool
	self          *Node
	members       map[string]*Node // all, contains self.
	clusterError  error
	client        *clientv3.Client
	ctx           context.Context
	cancel        context.CancelFunc
	workers       sync.WaitGroup
	stopOnce      sync.Once
	stopError     error
	ownedClient   bool
	healthMu      sync.RWMutex
	keepAliveTTL  time.Duration
	retryInterval time.Duration
	// deregisterCritical time.Duration
	schedulers          []*SingletonScheduler
	role                RoleType
	roleChangedChan     chan RoleType
	roleChangedListener RoleChangedListener
}

// New creates a provider with default etcd configuration.
func New() (*Provider, error) {
	return NewWithConfig("/protoactor", clientv3.Config{
		Endpoints:   []string{"127.0.0.1:2379"},
		DialTimeout: time.Second * 5,
	})
}

// NewWithConfig creates a provider using the specified etcd configuration.
func NewWithConfig(baseKey string, cfg clientv3.Config, opts ...Option) (*Provider, error) {
	c := defaultConfig()
	WithBaseKey(baseKey)(c)
	WithEtcdConfig(cfg)(c)
	for _, opt := range opts {
		opt(c)
	}
	if c.KeepAliveTTL <= 0 {
		c.KeepAliveTTL = defaultKeepAliveTTL
	}
	if c.RetryInterval <= 0 {
		c.RetryInterval = defaultRetryInterval
	}
	ownedClient := c.client == nil
	if ownedClient {
		var err error
		if c.client, err = clientv3.New(c.cfg); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Provider{
		client:              c.client,
		keepAliveTTL:        c.KeepAliveTTL,
		retryInterval:       c.RetryInterval,
		baseKey:             c.BaseKey,
		members:             map[string]*Node{},
		ctx:                 ctx,
		cancel:              cancel,
		ownedClient:         ownedClient,
		role:                Follower,
		roleChangedChan:     make(chan RoleType, 1),
		roleChangedListener: c.RoleChanged,
	}
	return p, nil
}

func (p *Provider) init(c *cluster.Cluster) error {
	if err := p.ctx.Err(); err != nil {
		return err
	}
	p.cluster = c
	addr := p.cluster.ActorSystem.Address()
	host, port, err := splitHostPort(addr)
	if err != nil {
		return err
	}

	p.cluster = c
	p.clusterName = p.cluster.Config.Name
	memberID := p.cluster.ActorSystem.ID
	knownKinds := c.GetClusterKinds()
	nodeName := fmt.Sprintf("%v@%v", p.clusterName, memberID)
	p.self = NewNode(nodeName, host, port, knownKinds)
	p.self.SetMeta("id", p.getID())
	return nil
}

// StartMember registers the node in etcd and starts watching for updates.
func (p *Provider) StartMember(c *cluster.Cluster) error {
	if err := p.init(c); err != nil {
		_ = p.Shutdown(false)
		return err
	}
	// register self
	if err := p.registerService(); err != nil {
		_ = p.Shutdown(false)
		return err
	}

	// fetch memberlist
	nodes, _, err := p.fetchNodes(p.ctx)
	if err != nil {
		_ = p.Shutdown(false)
		return err
	}
	// initialize members
	p.updateNodesWithSelf(nodes)
	p.publishClusterTopologyEvent()
	p.startRoleChangedNotifyLoop()
	p.updateLeadership()
	p.startWatching()
	p.startKeepAlive(p.ctx)
	return nil
}

// StartClient initializes the provider without registering the node.
func (p *Provider) StartClient(c *cluster.Cluster) error {
	if err := p.init(c); err != nil {
		_ = p.Shutdown(false)
		return err
	}
	nodes, _, err := p.fetchNodes(p.ctx)
	if err != nil {
		_ = p.Shutdown(false)
		return err
	}
	// initialize members
	p.updateNodes(nodes)
	p.publishClusterTopologyEvent()
	p.startWatching()
	return nil
}

// Shutdown deregisters the node and stops background tasks.
func (p *Provider) Shutdown(_ bool) error {
	p.stopOnce.Do(func() {
		p.cancel()
		p.workers.Wait()
		if p.role != Follower {
			p.role = Follower
			if listener := p.roleChangedListener; listener != nil {
				safeRun(p.cluster.Logger(), func() { listener.OnRoleChanged(Follower) })
			}
			for _, scheduler := range p.schedulers {
				safeRun(p.cluster.Logger(), func() { scheduler.OnRoleChanged(Follower) })
			}
		}
		if p.registered {
			p.stopError = p.deregisterService()
			p.registered = false
		}
		if p.ownedClient {
			p.stopError = errors.Join(p.stopError, p.client.Close())
		}
	})
	return p.stopError
}

func (p *Provider) keepAliveForever(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if p.self == nil {
		return fmt.Errorf("keepalive must be after initialize")
	}

	data, err := p.self.Serialize()
	if err != nil {
		return err
	}
	fullKey := p.getEtcdKey()

	var leaseID clientv3.LeaseID
	leaseID, err = p.newLeaseID(ctx)
	if err != nil {
		return err
	}
	p.setLeaseID(leaseID)

	if leaseID <= 0 {
		return fmt.Errorf("grant lease failed. leaseID=%d", leaseID)
	}
	_, err = p.client.Put(ctx, fullKey, string(data), clientv3.WithLease(leaseID))
	if err != nil {
		return err
	}
	kaRespCh, err := p.client.KeepAlive(ctx, leaseID)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case resp, ok := <-kaRespCh:
			if !ok || resp == nil {
				return fmt.Errorf("keepalive stream closed")
			}
		}
	}
}

func (p *Provider) startKeepAlive(ctx context.Context) {
	p.workers.Add(1)
	go func() {
		defer p.workers.Done()
		for ctx.Err() == nil {
			if err := p.keepAliveForever(ctx); err != nil && ctx.Err() == nil {
				p.cluster.Logger().Info("Failure refreshing service TTL. ReTrying...", slog.Duration("after", p.retryInterval), slog.Any("error", err))
			}
			if !p.waitRetry(ctx) {
				return
			}
		}
	}()
}

func (p *Provider) getID() string {
	return p.self.ID
}

func (p *Provider) getEtcdKey() string {
	return p.buildKey(p.clusterName, p.getID())
}

func (p *Provider) registerService() error {
	data, err := p.self.Serialize()
	if err != nil {
		return err
	}
	fullKey := p.getEtcdKey()
	leaseID := p.getLeaseID()
	if leaseID <= 0 {
		newLeaseID, err := p.newLeaseID(p.ctx)
		if err != nil {
			return err
		}
		leaseID = newLeaseID
		p.setLeaseID(leaseID)
	}
	// Even an ambiguous Put failure may have registered the key. Shutdown must
	// attempt to remove it after cancelling all possible writers.
	p.registered = true
	_, err = p.client.Put(p.ctx, fullKey, string(data), clientv3.WithLease(leaseID))
	if err != nil {
		return err
	}
	return nil
}

func (p *Provider) deregisterService() error {
	ctx, cancel := context.WithTimeout(context.Background(), p.keepAliveTTL)
	defer cancel()
	fullKey := p.getEtcdKey()
	_, err := p.client.Delete(ctx, fullKey)
	return err
}

func (p *Provider) handleWatchResponse(resp clientv3.WatchResponse) map[string]*Node {
	changes := map[string]*Node{}
	for _, ev := range resp.Events {
		key := string(ev.Kv.Key)
		nodeID, err := getNodeID(key, "/")
		if err != nil {
			p.cluster.Logger().Error("Invalid member.", slog.String("key", key))
			continue
		}

		switch ev.Type {
		case clientv3.EventTypePut:
			node, err := NewNodeFromBytes(ev.Kv.Value)
			if err != nil {
				p.cluster.Logger().Error("Invalid member.", slog.String("key", key))
				continue
			}
			if p.self.Equal(node) {
				p.cluster.Logger().Debug("Skip self.", slog.String("key", key))
				continue
			}
			if _, ok := p.members[nodeID]; ok {
				p.cluster.Logger().Debug("Update member.", slog.String("key", key))
			} else {
				p.cluster.Logger().Debug("New member.", slog.String("key", key))
			}
			changes[nodeID] = node
			node.SetMeta(metaKeyID, nodeID)
			node.SetMeta(metaKeySeq, fmt.Sprintf("%d", ev.Kv.Lease))
		case clientv3.EventTypeDelete:
			// Earlier events in this response may have introduced this member.
			node, ok := changes[nodeID]
			if !ok {
				node, ok = p.members[nodeID]
			}
			if !ok {
				continue
			}
			// An expired lease does not mean this running member has left.
			// Publishing its departure would permanently block its identity in
			// MemberList, even after keepalive registers a replacement lease.
			if p.self.Equal(node) {
				p.cluster.Logger().Debug("Skip self.", slog.String("key", key))
				continue
			}
			p.cluster.Logger().Debug("Delete member.", slog.String("key", key))
			cloned := *node
			cloned.SetAlive(false)
			changes[nodeID] = &cloned
		default:
			p.cluster.Logger().Error("Invalid etcd event.type.", slog.String("key", key),
				slog.String("type", ev.Type.String()))
		}
	}
	return changes
}

func (p *Provider) keepWatching(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Every new stream starts with an authoritative snapshot, including after
	// closure or compaction. Replace the cache to purge missed deletions.
	nodes, revision, err := p.fetchNodes(ctx)
	if err != nil {
		return err
	}
	if p.registered {
		p.updateNodesWithSelf(nodes)
		p.updateLeadership()
	} else {
		p.updateNodes(nodes)
	}
	p.publishClusterTopologyEvent()

	// Keep this cursor local: leadership reads can observe a later revision.
	// etcd replays changes committed between the snapshot and Watch creation.
	clusterKey := p.buildKey(p.clusterName) + "/"
	stream := p.client.Watch(ctx, clusterKey, clientv3.WithPrefix(), clientv3.WithRev(revision+1))
	return p.consumeWatch(ctx, stream)
}

func (p *Provider) consumeWatch(ctx context.Context, stream clientv3.WatchChan) error {
	for {
		var resp clientv3.WatchResponse
		select {
		case <-ctx.Done():
			return ctx.Err()
		case response, ok := <-stream:
			if !ok {
				return nil
			}
			resp = response
		}
		if err := resp.Err(); err != nil {
			p.cluster.Logger().Error("Failure watching service.")
			return err
		}
		if len(resp.Events) <= 0 {
			continue
		}
		changes := p.handleWatchResponse(resp)
		p.updateNodesWithChanges(changes)
		if p.registered {
			p.updateLeadership()
		}
		p.publishClusterTopologyEvent()
	}
}

func (p *Provider) startWatching() {
	ctx := p.ctx
	p.workers.Add(1)
	go func() {
		defer p.workers.Done()
		//recover
		defer func() {
			if r := recover(); r != nil {
				p.cluster.Logger().Error("Recovered from panic in keepWatching.", slog.Any("error", r))
				p.setHealthError(fmt.Errorf("keepWatching panic: %v", r))
			}
		}()
		for ctx.Err() == nil {
			if err := p.keepWatching(ctx); err != nil && ctx.Err() == nil {
				p.cluster.Logger().Error("Failed to keepWatching.", slog.Any("error", err))
				p.setHealthError(err)
			}
			if !p.waitRetry(ctx) {
				return
			}
		}
	}()
}

// GetHealthStatus returns an error if the cluster health status has problems
func (p *Provider) GetHealthStatus() error {
	p.healthMu.RLock()
	defer p.healthMu.RUnlock()
	return p.clusterError
}

func (p *Provider) setHealthError(err error) {
	p.healthMu.Lock()
	defer p.healthMu.Unlock()
	p.clusterError = err
}

func (p *Provider) waitRetry(ctx context.Context) bool {
	timer := time.NewTimer(p.retryInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (p *Provider) buildKey(names ...string) string {
	return strings.Join(append([]string{p.baseKey}, names...), "/")
}

func (p *Provider) fetchNodes(ctx context.Context) ([]*Node, int64, error) {
	key := p.buildKey(p.clusterName) + "/"
	resp, err := p.client.Get(ctx, key, clientv3.WithPrefix())
	if err != nil {
		return nil, 0, err
	}
	var nodes []*Node
	for _, kv := range resp.Kvs {
		node := Node{}
		if err := node.Deserialize(kv.Value); err != nil {
			return nil, 0, err
		}
		nodes = append(nodes, &node)
		if kv.Lease > 0 {
			node.SetMeta(metaKeySeq, fmt.Sprintf("%d", kv.Lease))
			node.SetMeta(metaKeyID, node.ID)
		}
	}
	return nodes, resp.Header.GetRevision(), nil
}

func (p *Provider) updateNodes(members []*Node) {
	p.members = make(map[string]*Node, len(members))
	for _, member := range members {
		p.members[member.ID] = member
	}
}

func (p *Provider) updateNodesWithSelf(members []*Node) {
	p.updateNodes(members)
	p.members[p.self.ID] = p.self
}

func (p *Provider) updateNodesWithChanges(changes map[string]*Node) {
	for memberID, member := range changes {
		p.members[memberID] = member
		if !member.IsAlive() {
			delete(p.members, memberID)
		}
	}
}

func (p *Provider) createClusterTopologyEvent() []*cluster.Member {
	res := make([]*cluster.Member, len(p.members))
	i := 0
	for _, m := range p.members {
		res[i] = m.MemberStatus()
		i++
	}
	return res
}

func (p *Provider) publishClusterTopologyEvent() {
	res := p.createClusterTopologyEvent()
	p.cluster.Logger().Info("Update cluster.", slog.Int("members", len(res)))
	// for _, m := range res {
	// 	plog.Info("\t", log.Object("member", m))
	// }
	p.cluster.MemberList.UpdateClusterTopology(res)
	// p.cluster.ActorSystem.EventStream.Publish(res)
}

func (p *Provider) getLeaseID() clientv3.LeaseID {
	return (clientv3.LeaseID)(atomic.LoadInt64((*int64)(&p.leaseID)))
}

func (p *Provider) setLeaseID(leaseID clientv3.LeaseID) {
	atomic.StoreInt64((*int64)(&p.leaseID), (int64)(leaseID))
}

func (p *Provider) newLeaseID(ctx context.Context) (clientv3.LeaseID, error) {
	ttlSecs := int64((p.keepAliveTTL + time.Second - 1) / time.Second)
	if ttlSecs < 1 {
		ttlSecs = 1
	}
	resp, err := p.client.Grant(ctx, ttlSecs)
	if err != nil {
		return 0, err
	}
	return resp.ID, nil
}

func splitHostPort(addr string) (host string, port int, err error) {
	if h, p, e := net.SplitHostPort(addr); e != nil {
		if addr != "nonhost" {
			err = e
		}
		host = "nonhost"
		port = -1
	} else {
		host = h
		port, err = strconv.Atoi(p)
	}
	return
}

// RegisterSingletonScheduler adds a singleton scheduler to be notified on role changes.
func (p *Provider) RegisterSingletonScheduler(scheduler *SingletonScheduler) {
	p.schedulers = append(p.schedulers, scheduler)
}

// 修改现有的角色变化处理逻辑
func (p *Provider) updateLeadership() {
	role := Follower
	nodes, _, err := p.fetchNodes(p.ctx)
	if err != nil {
		if p.ctx.Err() == nil {
			p.cluster.Logger().Error("Failed to fetch nodes in updateLeadership.", slog.Any("error", err))
		}
		return
	}

	if p.isLeaderOf(nodes) {
		role = Leader
	}
	if role != p.role {
		p.cluster.Logger().Info("Role changed.", slog.String("from", p.role.String()), slog.String("to", role.String()))
		p.role = role
		select {
		case p.roleChangedChan <- role:
		case <-p.ctx.Done():
			return
		}

		// 通知所有注册的 SingletonScheduler
		for _, scheduler := range p.schedulers {
			safeRun(p.cluster.Logger(), func() {
				scheduler.OnRoleChanged(role)
			})
		}
	}
}

func safeRun(logger *slog.Logger, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			logger.Warn("OnRoleChanged.", slog.Any("error", fmt.Errorf("%v\n%s", r, string(getRunTimeStack()))))
		}
	}()
	fn()
}

func getRunTimeStack() []byte {
	const size = 64 << 10
	buf := make([]byte, size)
	return buf[:runtime.Stack(buf, false)]
}

func (p *Provider) isLeaderOf(ns []*Node) bool {
	if ns == nil {
		return false
	}
	if len(ns) == 1 && p.self != nil && ns[0].ID == p.self.ID {
		return true
	}
	var minSeq int
	for _, node := range ns {
		if !node.IsAlive() {
			continue
		}
		if seq := node.GetSeq(); (seq > 0 && seq < minSeq) || minSeq == 0 {
			minSeq = seq
		}
	}
	//for _, node := range ns {
	//	if p.self != nil && node.ID == p.self.ID {
	//		return minSeq > 0 && minSeq == p.self.GetSeq()
	//	}
	//}
	if minSeq <= 0 { // 没有在线actor
		return true
	}
	if p.self != nil && int64(p.getLeaseID()) <= int64(minSeq) {
		return true
	}
	return false
}

func (p *Provider) startRoleChangedNotifyLoop() {
	p.workers.Add(1)
	go func() {
		defer p.workers.Done()
		for {
			var role RoleType
			select {
			case <-p.ctx.Done():
				return
			case role = <-p.roleChangedChan:
			}
			if lis := p.roleChangedListener; lis != nil {
				safeRun(p.cluster.Logger(), func() { lis.OnRoleChanged(role) })
			}
		}
	}()
}
