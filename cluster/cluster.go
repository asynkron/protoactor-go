// Package cluster enables distributed actors and grain management.
package cluster

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/asynkron/gofun/set"

	"github.com/asynkron/protoactor-go/actor"
	clustermetrics "github.com/asynkron/protoactor-go/cluster/metrics"
	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/asynkron/protoactor-go/extensions"
	"github.com/asynkron/protoactor-go/remote"
)

var extensionID = extensions.NextExtensionID()

// Cluster coordinates virtual actors, membership, remoting, and cluster pubsub.
type Cluster struct {
	ActorSystem    *actor.ActorSystem
	Config         *Config
	Gossip         *Gossiper
	PubSub         *PubSub
	Remote         *remote.Remote
	PidCache       *PidCacheValue
	MemberList     *MemberList
	IdentityLookup IdentityLookup
	kinds          map[string]*ActivatedKind
	context        Context

	metrics        *clustermetrics.ClusterMetrics
	metricsEnabled bool

	topologySubscription *eventstream.Subscription
	providerStarted      bool
	shutdownOnce         sync.Once
}

var _ extensions.Extension = &Cluster{}

// New creates and registers a cluster extension and its remoting endpoint.
// It panics before creating services if remoting authentication is missing or
// invalid, or if the actor system already has a remoting endpoint.
func New(actorSystem *actor.ActorSystem, config *Config) *Cluster {
	if err := config.RemoteConfig.ValidateAuthentication(); err != nil {
		panic(err)
	}
	c := &Cluster{
		ActorSystem: actorSystem,
		Config:      config,
		kinds:       map[string]*ActivatedKind{},
		Remote:      remote.NewRemote(actorSystem, config.RemoteConfig),
	}
	actorSystem.Extensions.Register(c)

	if actorSystem.Config.MetricsEnabled {
		c.metrics = clustermetrics.NewClusterMetrics(actorSystem.Logger())
		c.metricsEnabled = true
	}

	c.context = config.ClusterContextProducer(c)
	c.PidCache = NewPidCache()
	c.MemberList = NewMemberList(c)
	c.subscribeToTopologyEvents()

	var err error
	c.Gossip, err = newGossiper(c)
	c.PubSub = NewPubSub(c)

	if err != nil {
		panic(err)
	}

	return c
}

func (c *Cluster) subscribeToTopologyEvents() {
	c.topologySubscription = c.ActorSystem.EventStream.Subscribe(func(evt interface{}) {
		if clusterTopology, ok := evt.(*ClusterTopology); ok && clusterTopology != nil {
			for _, member := range clusterTopology.Left {
				c.PidCache.RemoveByMember(member)
			}
			if c.metricsEnabled {
				c.metrics.ClusterMembersCount.Set(int64(len(clusterTopology.Members)))
			}
		}
	})
}

// MetricsEnabled reports whether cluster metrics are enabled.
func (c *Cluster) MetricsEnabled() bool { return c.metricsEnabled }

// Metrics returns this cluster's metrics instruments, if enabled.
func (c *Cluster) Metrics() *clustermetrics.ClusterMetrics { return c.metrics }

// VirtualActorCount returns the number of local virtual actors.
func (c *Cluster) VirtualActorCount() int64 {
	var total int64
	for _, k := range c.kinds {
		total += int64(k.Count())
	}
	return total
}

// ExtensionID identifies the cluster extension.
func (c *Cluster) ExtensionID() extensions.ExtensionID {
	return extensionID
}

// GetCluster returns the registered cluster, or nil if the system has none.
func GetCluster(actorSystem *actor.ActorSystem) *Cluster {
	if actorSystem == nil || actorSystem.Extensions == nil {
		return nil
	}
	cluster, _ := actorSystem.Extensions.Get(extensionID).(*Cluster)
	return cluster
}

// GetBlockedMembers returns a snapshot of the blocked member IDs.
func (c *Cluster) GetBlockedMembers() set.Set[string] {
	if c.Remote == nil {
		return set.NewImmutable[string]()
	}
	return c.Remote.BlockList().BlockedMembers()
}

// StartMember starts remoting and joins the cluster as a member.
func (c *Cluster) StartMember() {
	c.requireAuthenticatedRemote()
	cfg := c.Config

	c.initKinds()

	c.Remote.Start()

	address := c.ActorSystem.Address()
	c.Logger().Info("Starting Proto.Actor cluster member", slog.String("address", address))

	c.IdentityLookup = cfg.IdentityLookup
	c.IdentityLookup.Setup(c, c.GetClusterKinds(), false)

	// Listen for topology updates before the provider publishes its initial snapshot.
	if err := c.Gossip.StartGossiping(); err != nil {
		panic(err)
	}
	c.PubSub.Start()
	c.MemberList.InitializeTopologyConsensus()

	if err := cfg.ClusterProvider.StartMember(c); err != nil {
		panic(err)
	}
	c.providerStarted = true

	time.Sleep(1 * time.Second)
}

// GetClusterKinds lists the kinds hosted on this member.
func (c *Cluster) GetClusterKinds() []string {
	keys := make([]string, 0, len(c.kinds))
	for k := range c.kinds {
		keys = append(keys, k)
	}

	return keys
}

// StartClient starts a client that can locate actors without hosting kinds.
func (c *Cluster) StartClient() {
	c.requireAuthenticatedRemote()
	cfg := c.Config

	c.Remote.Start()

	address := c.ActorSystem.Address()
	c.Logger().Info("Starting Proto.Actor cluster-client", slog.String("address", address))

	c.IdentityLookup = cfg.IdentityLookup
	c.IdentityLookup.Setup(c, c.GetClusterKinds(), true)

	if err := cfg.ClusterProvider.StartClient(c); err != nil {
		panic(err)
	}
	c.providerStarted = true
	c.PubSub.Start()
}

func (c *Cluster) requireAuthenticatedRemote() {
	if !c.Remote.AuthenticationEnabled() || c.Remote != remote.GetRemote(c.ActorSystem) {
		panic("cluster members and clients require their own authenticated remoting endpoint")
	}
}

// Shutdown stops the provider, routing and remoting once. Graceful members
// announce their departure while they can still send gossip to peers.
func (c *Cluster) Shutdown(graceful bool) {
	c.shutdownOnce.Do(func() {
		if graceful && c.Gossip != nil && c.Gossip.pid != nil && c.MemberList.Length() > 1 {
			if err := c.Gossip.SetStateRequest(GracefullyLeftKey, &emptypb.Empty{}); err == nil {
				c.Gossip.SendState()
				// Allow two rounds as in Proto.Cluster. Bound the wait for
				// applications that run gossip manually or at long intervals.
				time.Sleep(2 * min(c.Config.GossipInterval, time.Second))
			}
		}

		if c.providerStarted {
			if err := c.Config.ClusterProvider.Shutdown(graceful); err != nil {
				c.Logger().Error("Stopping cluster provider", slog.Any("error", err))
			}
		}
		if c.Gossip != nil {
			c.Gossip.Shutdown()
		}
		if c.PubSub != nil {
			c.PubSub.stop()
		}
		if c.IdentityLookup != nil {
			c.IdentityLookup.Shutdown()
		}
		if c.MemberList != nil {
			c.MemberList.stopMemberList()
		}
		if c.topologySubscription != nil {
			c.ActorSystem.EventStream.Unsubscribe(c.topologySubscription)
		}
		if c.Remote != nil {
			c.Remote.Shutdown(graceful)
		}
		c.ActorSystem.Shutdown()
		c.Logger().Info("Stopped Proto.Actor cluster", slog.String("address", c.ActorSystem.Address()))
	})
}

// Get resolves the PID for the given identity and kind.
// It returns nil if the kind is not registered or the activation fails.
func (c *Cluster) Get(identity string, kind string) *actor.PID {
	if c.IdentityLookup == nil {
		return nil
	}
	return c.IdentityLookup.Get(NewClusterIdentity(identity, kind))
}

func (c *Cluster) getWithContext(ctx context.Context, identity, kind string) *actor.PID {
	if lookup, ok := c.IdentityLookup.(interface {
		GetWithContext(context.Context, *ClusterIdentity) *actor.PID
	}); ok && ctx.Done() != nil {
		return lookup.GetWithContext(ctx, NewClusterIdentity(identity, kind))
	}
	return c.Get(identity, kind)
}

// Request sends a request to a virtual actor and waits for its reply.
func (c *Cluster) Request(identity string, kind string, message interface{}, option ...GrainCallOption) (interface{}, error) {
	return c.context.Request(identity, kind, message, option...)
}

// RequestWithContext sends a request to a virtual actor with cancellation.
// Custom cluster contexts can implement RequestWithContext to honor cancellation
// during the call. Legacy contexts are checked before the call.
func (c *Cluster) RequestWithContext(ctx context.Context, identity, kind string, message any, opts ...GrainCallOption) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if requester, ok := c.context.(interface {
		RequestWithContext(context.Context, string, string, any, ...GrainCallOption) (any, error)
	}); ok {
		return requester.RequestWithContext(ctx, identity, kind, message, opts...)
	}
	return c.Request(identity, kind, message, opts...)
}

// RequestFuture sends a request and returns its future.
func (c *Cluster) RequestFuture(identity string, kind string, message interface{}, option ...GrainCallOption) (actor.Future, error) {
	return c.context.RequestFuture(identity, kind, message, option...)
}

// GetClusterKind returns a hosted kind or nil if it is not registered.
func (c *Cluster) GetClusterKind(kind string) *ActivatedKind {
	k, ok := c.kinds[kind]
	if !ok {
		c.Logger().Error("Invalid kind", slog.String("kind", kind))

		return nil
	}

	return k
}

// TryGetClusterKind looks up a hosted kind without logging a missing kind.
func (c *Cluster) TryGetClusterKind(kind string) (*ActivatedKind, bool) {
	k, ok := c.kinds[kind]

	return k, ok
}

func (c *Cluster) initKinds() {
	for name, kind := range c.Config.Kinds {
		c.kinds[name] = kind.Build(c)
	}
	c.ensureTopicKindRegistered()
}

// ensureTopicKindRegistered ensures that the topic kind is registered in the cluster
// if topic kind is not registered, it will be registered automatically
func (c *Cluster) ensureTopicKindRegistered() {
	if _, ok := c.kinds[TopicActorKind]; !ok {
		store := &EmptyKeyValueStore[*Subscribers]{}

		c.kinds[TopicActorKind] = NewKind(TopicActorKind, actor.PropsFromProducer(func() actor.Actor {
			return NewTopicActor(store, c.Logger())
		})).Build(c)
	}
}

// Logger returns the cluster's actor system logger.
func (c *Cluster) Logger() *slog.Logger {
	return c.ActorSystem.Logger()
}
