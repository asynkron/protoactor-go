// Package consul provides a Consul-based cluster provider.
package consul

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asynkron/protoactor-go/actor"

	"github.com/asynkron/protoactor-go/cluster"
	"github.com/hashicorp/consul/api"
)

// ErrProviderShuttingDown is returned when operations occur during provider shutdown.
var ErrProviderShuttingDown = fmt.Errorf("consul cluster provider is shutting down")

// ProviderShuttingDownError is retained for backward compatibility.
//
//lint:ignore ST1012 deprecated: use ErrProviderShuttingDown instead
var ProviderShuttingDownError = ErrProviderShuttingDown

// Provider integrates Consul as a cluster provider for Proto.Actor.
type Provider struct {
	cluster            *cluster.Cluster
	shutdown           atomic.Bool
	id                 string
	clusterName        string
	address            string
	port               int
	knownKinds         []string
	index              uint64 // consul blocking index
	client             *api.Client
	ttl                time.Duration
	refreshTTL         time.Duration
	ctx                context.Context
	cancel             context.CancelFunc
	monitorDone        chan struct{}
	stopOnce           sync.Once
	deregisterCritical time.Duration
	blockingWaitTime   time.Duration
	pid                *actor.PID
	consulConfig       *api.Config
}

// New creates a new Consul provider with default configuration.
func New(opts ...Option) (*Provider, error) {
	return NewWithConfig(&api.Config{}, opts...)
}

// NewWithConfig creates a new Consul provider using the supplied Consul config.
func NewWithConfig(consulConfig *api.Config, opts ...Option) (*Provider, error) {
	client, err := api.NewClient(consulConfig)
	if err != nil {
		return nil, err
	}
	p := &Provider{
		client:             client,
		ttl:                3 * time.Second,
		refreshTTL:         1 * time.Second,
		deregisterCritical: 60 * time.Second,
		blockingWaitTime:   20 * time.Second,
		consulConfig:       consulConfig,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p, nil
}

func (p *Provider) init(c *cluster.Cluster) error {
	if p.shutdown.Load() {
		return ErrProviderShuttingDown
	}
	knownKinds := c.GetClusterKinds()
	clusterName := c.Config.Name
	memberID := c.ActorSystem.ID

	host, port, err := c.ActorSystem.GetHostPort()
	if err != nil {
		return err
	}

	p.cluster = c
	p.id = memberID
	p.clusterName = clusterName
	p.address = host
	p.port = port
	p.knownKinds = knownKinds
	p.ctx, p.cancel = context.WithCancel(context.Background())
	return nil
}

// StartMember connects the provider to Consul and registers the node as a member.
func (p *Provider) StartMember(c *cluster.Cluster) error {
	err := p.init(c)
	if err != nil {
		return err
	}

	p.pid, err = c.ActorSystem.Root.SpawnNamed(actor.PropsFromProducer(func() actor.Actor {
		return newProviderActor(p)
	}), "consul-provider")
	if err != nil {
		p.cancel()
		p.cluster.Logger().Error("Failed to start consul-provider actor", slog.Any("error", err))
		return err
	}

	return nil
}

// StartClient connects the provider to Consul without registering the node as a member.
func (p *Provider) StartClient(c *cluster.Cluster) error {
	if err := p.init(c); err != nil {
		return err
	}
	p.blockingStatusChange()
	if err := p.ctx.Err(); err != nil {
		return err
	}
	p.monitorMemberStatusChanges()
	return nil
}

// DeregisterMember removes the provider's service registration from Consul.
func (p *Provider) DeregisterMember() error {
	return p.deregisterService()
}

// Shutdown stops the provider and its internal actor.
func (p *Provider) Shutdown(_ bool) error {
	p.stopOnce.Do(func() {
		p.shutdown.Store(true)
		if p.cancel != nil {
			p.cancel()
		}
		if p.pid != nil {
			if err := p.cluster.ActorSystem.Root.StopFuture(p.pid).Wait(); err != nil {
				p.cluster.Logger().Error("Failed to stop consul-provider actor", slog.Any("error", err))
			}
			p.pid = nil
		}
		if p.monitorDone != nil {
			<-p.monitorDone
		}
	})

	return nil
}

func blockingUpdateTTL(p *Provider) error {
	return p.client.Agent().UpdateTTLOpts("service:"+p.id, "", api.HealthPassing, (&api.QueryOptions{}).WithContext(p.ctx))
}

func (p *Provider) registerService() error {
	s := &api.AgentServiceRegistration{
		ID:      p.id,
		Name:    p.clusterName,
		Tags:    p.knownKinds,
		Address: p.address,
		Port:    p.port,
		Meta: map[string]string{
			"id": p.id,
		},
		Check: &api.AgentServiceCheck{
			DeregisterCriticalServiceAfter: p.deregisterCritical.String(),
			TTL:                            p.ttl.String(),
		},
	}
	return p.client.Agent().ServiceRegisterOpts(s, (api.ServiceRegisterOpts{}).WithContext(p.ctx))
}

func (p *Provider) deregisterService() error {
	ctx, cancel := context.WithTimeout(context.Background(), p.ttl)
	defer cancel()
	return p.client.Agent().ServiceDeregisterOpts(p.id, (&api.QueryOptions{}).WithContext(ctx))
}

// call this directly after registering the service
func (p *Provider) blockingStatusChange() {
	p.notifyStatuses()
}

func (p *Provider) notifyStatuses() {
	statuses, meta, err := p.client.Health().Service(p.clusterName, "", false, (&api.QueryOptions{
		WaitIndex: p.index,
		WaitTime:  p.blockingWaitTime,
	}).WithContext(p.ctx))

	if err != nil {
		if p.ctx.Err() == nil {
			p.cluster.Logger().Error("Consul health query failed", slog.Any("error", err))
		}
		return
	}
	if p.ctx.Err() != nil {
		return
	}
	p.index = meta.LastIndex

	var members []*cluster.Member
	for _, v := range statuses {
		if len(v.Checks) > 0 && v.Checks.AggregatedStatus() == api.HealthPassing {
			memberID := v.Service.Meta["id"]
			if memberID == "" {
				memberID = fmt.Sprintf("%v@%v:%v", p.clusterName, v.Service.Address, v.Service.Port)
				p.cluster.Logger().Info("meta['id'] was empty, fixeds", slog.String("id", memberID))
			}
			members = append(members, &cluster.Member{
				Id:    memberID,
				Host:  v.Service.Address,
				Port:  int32(v.Service.Port),
				Kinds: v.Service.Tags,
			})
		}
	}
	// the reason why we want this in a batch and not as individual messages is that
	// if we have an atomic batch, we can calculate what nodes have left the cluster
	// passing events one by one, we can't know if someone left or just haven't changed status for a long time

	// publish the current cluster topology onto the event stream
	p.cluster.MemberList.UpdateClusterTopology(members)
}

func (p *Provider) monitorMemberStatusChanges() {
	p.monitorDone = make(chan struct{})
	go func() {
		defer close(p.monitorDone)
		for p.ctx.Err() == nil {
			p.notifyStatuses()
			// Also pace immediate errors and zero-index responses.
			timer := time.NewTimer(p.refreshTTL)
			select {
			case <-p.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
}
