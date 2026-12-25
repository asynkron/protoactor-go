// Package cluster_test_tool offers utilities for cluster-related tests.
package cluster_test_tool

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/test"
	"github.com/asynkron/protoactor-go/cluster/identitylookup/disthash"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

// ClusterFixture defines operations for managing a test cluster.
type ClusterFixture interface {
	GetMembers() []*cluster.Cluster
	GetClusterSize() int
	SpawnNode() *cluster.Cluster
	RemoveNode(node *cluster.Cluster, graceful bool)
	ShutDown()
}

// ClusterFixtureConfig holds configuration for building test clusters.
type ClusterFixtureConfig struct {
	GetClusterKinds    func() []*cluster.Kind
	GetClusterProvider func() cluster.ClusterProvider
	Configure          func(*cluster.Config) *cluster.Config
	GetIdentityLookup  func(clusterName string) cluster.IdentityLookup
	OnDeposing         func()
}

// ClusterFixtureOption configures a ClusterFixtureConfig.
type ClusterFixtureOption func(*ClusterFixtureConfig)

// WithGetClusterKinds sets the cluster kinds for the cluster fixture
func WithGetClusterKinds(getKinds func() []*cluster.Kind) ClusterFixtureOption {
	return func(c *ClusterFixtureConfig) {
		c.GetClusterKinds = getKinds
	}
}

// WithClusterConfigure sets the cluster configure function for the cluster fixture
func WithClusterConfigure(configure func(*cluster.Config) *cluster.Config) ClusterFixtureOption {
	return func(c *ClusterFixtureConfig) {
		c.Configure = configure
	}
}

// WithGetClusterProvider sets the cluster provider for the cluster fixture
func WithGetClusterProvider(getProvider func() cluster.ClusterProvider) ClusterFixtureOption {
	return func(c *ClusterFixtureConfig) {
		c.GetClusterProvider = getProvider
	}
}

// WithGetIdentityLookup sets the identity lookup function for the cluster fixture
func WithGetIdentityLookup(identityLookup func(clusterName string) cluster.IdentityLookup) ClusterFixtureOption {
	return func(c *ClusterFixtureConfig) {
		c.GetIdentityLookup = identityLookup
	}
}

// WithOnDeposing sets the on deposing function for the cluster fixture
func WithOnDeposing(onDeposing func()) ClusterFixtureOption {
	return func(c *ClusterFixtureConfig) {
		c.OnDeposing = onDeposing
	}
}

// InvalidIdentity represents a non-existing actor identity used in tests.
const InvalidIdentity string = "invalid"

// BaseClusterFixture implements common functionality for cluster fixtures.
type BaseClusterFixture struct {
	authenticationSecret string
	clusterName          string
	clusterSize          int
	config               *ClusterFixtureConfig
	members              []*cluster.Cluster
}

// NewBaseClusterFixture creates a BaseClusterFixture with the given cluster size.
func NewBaseClusterFixture(clusterSize int, opts ...ClusterFixtureOption) *BaseClusterFixture {
	config := &ClusterFixtureConfig{
		GetClusterKinds:    func() []*cluster.Kind { return make([]*cluster.Kind, 0) },
		GetClusterProvider: func() cluster.ClusterProvider { return test.NewTestProvider(test.NewInMemAgent()) },
		Configure:          func(c *cluster.Config) *cluster.Config { return c },
		GetIdentityLookup:  func(string) cluster.IdentityLookup { return disthash.New() },
		OnDeposing:         func() {},
	}
	for _, opt := range opts {
		opt(config)
	}

	fixture := &BaseClusterFixture{
		authenticationSecret: uuid.NewString(),
		clusterSize:          clusterSize,
		clusterName:          "test-cluster-" + uuid.NewString()[0:6],
		config:               config,
		members:              make([]*cluster.Cluster, 0),
	}
	return fixture
}

// Initialize initializes the cluster fixture
func (b *BaseClusterFixture) Initialize() {
	nodes := b.spawnClusterNodes()
	b.members = append(b.members, nodes...)
}

// GetMembers returns borrowed storage containing the current cluster members.
// Membership changes invalidate the view; callers must not mutate it.
func (b *BaseClusterFixture) GetMembers() []*cluster.Cluster {
	return b.members
}

// GetClusterSize returns the expected size of the cluster.
func (b *BaseClusterFixture) GetClusterSize() int {
	return b.clusterSize
}

// SpawnNode adds a new member to the cluster and returns it.
func (b *BaseClusterFixture) SpawnNode() *cluster.Cluster {
	node := b.spawnClusterMember()
	b.members = append(b.members, node)
	return node
}

// RemoveNode removes the given member from the cluster.
func (b *BaseClusterFixture) RemoveNode(node *cluster.Cluster, graceful bool) {
	found := false
	for i, member := range b.members {
		if member == node {
			found = true
			b.members = slices.Delete(b.members, i, i+1)
			member.Shutdown(graceful)
			break
		}
	}
	if !found {
		slog.Default().Error("node not found", slog.Any("node", node))
	}
}

// ShutDown disposes the fixture and stops all members.
func (b *BaseClusterFixture) ShutDown() {
	b.config.OnDeposing()
	b.waitForMembersToShutdown()
	clear(b.members)
	b.members = b.members[:0]
}

// spawnClusterNodes spawns a number of cluster nodes
func (b *BaseClusterFixture) spawnClusterNodes() []*cluster.Cluster {
	nodes := make([]*cluster.Cluster, 0, b.clusterSize)
	for i := 0; i < b.clusterSize; i++ {
		nodes = append(nodes, b.spawnClusterMember())
	}

	bgCtx := context.Background()
	timeoutCtx, cancel := context.WithTimeout(bgCtx, time.Second*10)
	defer cancel()
	group := new(errgroup.Group)
	for _, node := range nodes {
		group.Go(func() error {
			// TopologyConsensus reads the current consensus; it does not wait
			// for convergence. Join the query rather than detaching a waiter.
			node.MemberList.TopologyConsensus(timeoutCtx)
			return timeoutCtx.Err()
		})
	}
	err := group.Wait()
	if err != nil {
		panic("Failed to reach consensus")
	}

	return nodes
}

// spawnClusterMember spawns a cluster members
func (b *BaseClusterFixture) spawnClusterMember() *cluster.Cluster {
	config := cluster.Configure(b.clusterName, b.config.GetClusterProvider(), b.config.GetIdentityLookup(b.clusterName),
		remote.Configure("localhost", 0, remote.WithAuthentication(b.authenticationSecret)),
		cluster.WithKinds(b.config.GetClusterKinds()...),
	)
	config = b.config.Configure(config)

	system := actor.NewActorSystem()

	c := cluster.New(system, config)
	c.StartMember()
	return c
}

// waitForMembersToShutdown waits for the members to shutdown
func (b *BaseClusterFixture) waitForMembersToShutdown() {
	for _, member := range b.members {
		slog.Default().Info("Preparing shutdown for cluster member", slog.String("member", member.ActorSystem.ID))
	}

	group := new(errgroup.Group)
	for _, member := range b.members {
		group.Go(func() error {
			// Cluster shutdown has no cancellation contract. The test runner's
			// timeout bounds a hung test; returning early would leak owned work.
			slog.Default().Info("Shutting down cluster member", slog.String("member", member.ActorSystem.ID))
			member.Shutdown(true)
			return nil
		})
	}
	err := group.Wait()
	if err != nil {
		panic(err)
	}
}
