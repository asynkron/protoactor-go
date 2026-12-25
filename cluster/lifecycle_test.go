package cluster

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"
)

func TestGossiperShutdownReleasesLoopAndTopologySubscription(t *testing.T) {
	c := newClusterForTest("lifecycle", nil)
	c.Config.GossipInterval = time.Hour
	g, err := newGossiper(c)
	require.NoError(t, err)
	require.NoError(t, g.StartGossiping())
	t.Cleanup(g.Shutdown)
	g.Shutdown()
	select {
	case <-g.loopDone:
	default:
		t.Fatal("gossip loop outlived shutdown")
	}
	var forwarded atomic.Bool
	subscription := c.ActorSystem.EventStream.Subscribe(func(event any) {
		if dead, ok := event.(*actor.DeadLetterEvent); ok {
			if _, ok := dead.Message.(localClusterTopology); ok {
				forwarded.Store(true)
			}
		}
	})
	t.Cleanup(func() { c.ActorSystem.EventStream.Unsubscribe(subscription) })
	c.ActorSystem.EventStream.Publish(&ClusterTopology{})
	require.False(t, forwarded.Load(), "stopped gossip must not forward subsequent topology events")
	g.Shutdown()
}

func TestStoppedMemberListDoesNotConsumeGossip(t *testing.T) {
	system := actor.NewActorSystem()
	config := Configure("lifecycle", nil, nil, remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := New(system, config)

	publishBlocked := func(id string) {
		value, err := anypb.New(&ClusterTopology{Blocked: []string{id}})
		require.NoError(t, err)
		c.ActorSystem.EventStream.Publish(&GossipUpdate{Key: TopologyKey, Value: value})
	}
	publishBlocked("before")
	require.True(t, c.Remote.BlockList().IsBlocked("before"))
	c.MemberList.stopMemberList()
	c.MemberList.stopMemberList()
	publishBlocked("after")
	require.False(t, c.Remote.BlockList().IsBlocked("after"))
}

type shutdownLookup struct {
	fakeIdentityLookup
	calls atomic.Int32
}

func (l *shutdownLookup) Shutdown() { l.calls.Add(1) }

func TestClusterShutdownBeforeStart(t *testing.T) {
	system := actor.NewActorSystem()
	require.Nil(t, GetCluster(system))
	require.Nil(t, GetPubSub(system))
	require.Nil(t, remote.GetRemote(system))
	c := New(system, Configure("early", newInmemoryProvider(), nil, remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000"))))
	require.Nil(t, c.Get("id", "kind"))
	require.Zero(t, c.GetBlockedMembers().Size())
	c.Shutdown(true)
	c.Shutdown(true)
	require.True(t, system.IsStopped())
}

func TestClusterClientShutdownOnce(t *testing.T) {
	for _, graceful := range []bool{false, true} {
		name := "immediate"
		if graceful {
			name = "graceful"
		}
		t.Run(name, func(t *testing.T) {
			system := actor.NewActorSystem()
			lookup := new(shutdownLookup)
			c := New(system, Configure(t.Name(), newInmemoryProvider(), lookup, remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000"))))
			c.StartClient()
			c.PidCache.Set("id", "kind", actor.NewPID("peer:42", "worker"))
			var calls sync.WaitGroup
			for range 8 {
				calls.Go(func() { c.Shutdown(graceful) })
			}
			calls.Wait()
			require.True(t, system.IsStopped())
			require.Equal(t, int32(1), lookup.calls.Load())
			for _, name := range []string{PubSubDeliveryName, "activator", "EndpointSupervisor"} {
				_, ok := system.ProcessRegistry.GetLocal(name)
				require.False(t, ok, name)
			}
			system.EventStream.Publish(&ClusterTopology{Left: Members{{Host: "peer", Port: 42}}})
			_, ok := c.PidCache.Get("id", "kind")
			require.True(t, ok, "stopped cluster must release its topology subscriber")
		})
	}
}

func TestClusterAnnouncesDepartureBeforeStopping(t *testing.T) {
	start := func() (*Cluster, *Member) {
		c := newClusterForTest(t.Name(), nil)
		c.Config.GossipInterval = 100 * time.Millisecond
		c.Remote.Start()
		require.NoError(t, c.Gossip.StartGossiping())
		t.Cleanup(func() { c.Shutdown(false) })
		host, port, err := c.ActorSystem.GetHostPort()
		require.NoError(t, err)
		return c, &Member{Id: c.ActorSystem.ID, Host: host, Port: int32(port)}
	}
	a, first := start()
	b, second := start()
	for _, c := range []*Cluster{a, b} {
		c.MemberList.UpdateClusterTopology(Members{first, second})
	}
	// Wait for one exchange so the test observes the departure on an established connection.
	require.Eventually(t, func() bool {
		state, err := b.Gossip.GetState(HeartbeatKey)
		return err == nil && state[first.Id].GetSequenceNumber() > 0
	}, 5*time.Second, 10*time.Millisecond)
	a.Shutdown(true)
	require.Eventually(t, func() bool {
		return b.Remote.BlockList().IsBlocked(first.Id) && !b.MemberList.ContainsMemberID(first.Id)
	}, 5*time.Second, 10*time.Millisecond)
	require.False(t, b.Remote.BlockList().IsBlocked(second.Id))
}

type roundRobinMembers struct {
	MemberStrategy
	members Members
}

func (s *roundRobinMembers) GetAllMembers() Members { return s.members }

func TestRoundRobinWrapAndEmpty(t *testing.T) {
	source := new(roundRobinMembers)
	rr := NewSimpleRoundRobin(source)
	require.Empty(t, rr.GetByRoundRobin())
	source.members = newMembersForTest(1)
	require.Equal(t, source.members[0].Address(), rr.GetByRoundRobin())
	source.members = newMembersForTest(2)
	for _, boundary := range []uint64{math.MaxInt32, math.MaxInt64, math.MaxUint64} {
		rr.index.Store(boundary)
		require.Equal(t, source.members[0].Address(), rr.GetByRoundRobin())
		require.Equal(t, source.members[1].Address(), rr.GetByRoundRobin())
	}
}

func TestPidCacheRemoveMissingMember(t *testing.T) {
	cache := NewPidCache()
	cache.Set("a", "b", actor.NewPID("host:1", "worker"))
	cache.RemoveByMember(nil)
	_, found := cache.Get("a", "b")
	require.True(t, found)
}
