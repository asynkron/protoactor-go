package cluster

import (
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
	config := Configure("lifecycle", nil, nil, remote.Configure("127.0.0.1", 0))
	c := New(system, config)
	c.Remote = remote.NewRemote(system, config.RemoteConfig)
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
