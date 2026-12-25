package cluster

import (
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/asynkron/gofun/set"
	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster/gossip"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestInformer_RejectsSelfAndBlockedAndNilState(t *testing.T) {
	t.Parallel()

	blocked := set.New("blocked-member")
	inf := newInformer("self-member", func() set.Set[string] { return blocked }, 3, 10, slog.Default())
	inf.SetState("key", wrapperspb.String("local-val"))

	anyPoison, err := anypb.New(wrapperspb.String("poisoned"))
	require.NoError(t, err)
	anyPeer, err := anypb.New(wrapperspb.String("peer-val"))
	require.NoError(t, err)

	// Nil remote state must not panic.
	assert.Nil(t, inf.ReceiveState(nil))

	// Attempt to overwrite self with MaxInt64, inject blocked member, inject nil entries, and inject a valid peer.
	remoteState := &GossipState{
		Members: map[string]*GossipMemberState{
			"self-member": {
				Values: map[string]*GossipKeyValue{
					"key": {SequenceNumber: math.MaxInt64, Value: anyPoison},
				},
			},
			"blocked-member": {
				Values: map[string]*GossipKeyValue{
					"key": {SequenceNumber: 5, Value: anyPoison},
				},
			},
			"nil-member": nil,
			"peer-member": {
				Values: map[string]*GossipKeyValue{
					"nil-val": nil,
					"key":     {SequenceNumber: 1, Value: anyPeer},
				},
			},
		},
	}

	updates := inf.ReceiveState(remoteState)
	require.Len(t, updates, 1)
	assert.Equal(t, "peer-member", updates[0].MemberID)

	got := inf.GetState("key")
	require.Contains(t, got, "self-member")
	require.Contains(t, got, "peer-member")
	assert.NotContains(t, got, "blocked-member")

	var selfVal wrapperspb.StringValue
	require.NoError(t, got["self-member"].Value.UnmarshalTo(&selfVal))
	assert.Equal(t, "local-val", selfVal.Value)

	// Now block peer-member (and a dotted IP-style member ID) and verify SendState purges banned members and offsets.
	dottedID := "k8scluster@10.0.0.5:8080"
	inf.otherMembers = []*Member{
		{Id: "peer-member", Host: "10.0.0.2", Port: 8080},
		{Id: dottedID, Host: "10.0.0.5", Port: 8080},
	}
	inf.committedOffsets[watermarkKey{targetMemberID: "peer-member", memberID: "self-member"}] = 1
	inf.committedOffsets[watermarkKey{targetMemberID: dottedID, memberID: "self-member"}] = 1
	inf.committedOffsets[watermarkKey{targetMemberID: "healthy-peer", memberID: dottedID}] = 1

	// Capture a delta before banning dottedID; late CommitOffsets after purge must NOT resurrect banned offsets.
	lateDelta := inf.GetMemberStateDelta("healthy-peer")
	blocked = set.New("blocked-member", "peer-member", dottedID)
	inf.SendState(func(*MemberStateDelta, *Member) {})
	assert.NotContains(t, inf.state.Members, "peer-member")
	assert.NotContains(t, inf.committedOffsets, watermarkKey{targetMemberID: "peer-member", memberID: "self-member"})
	assert.NotContains(t, inf.committedOffsets, watermarkKey{targetMemberID: dottedID, memberID: "self-member"})
	assert.NotContains(t, inf.committedOffsets, watermarkKey{targetMemberID: "healthy-peer", memberID: dottedID})
	assert.Empty(t, inf.otherMembers, "blocked members must be filtered out of otherMembers")

	lateDelta.CommitOffsets()
	assert.NotContains(t, inf.committedOffsets, watermarkKey{targetMemberID: "healthy-peer", memberID: dottedID})
	assert.NotContains(t, inf.committedOffsets, watermarkKey{targetMemberID: "healthy-peer", memberID: "peer-member"})
}

func TestInformer_GetMemberStateDeltaDoesNotAliasCommittedOffsets(t *testing.T) {
	t.Parallel()

	inf := newInformer("member1", func() set.Set[string] { return set.New[string]() }, 3, 10, slog.Default())
	inf.SetState("heartbeat", &MemberHeartbeat{ActorStatistics: &ActorStatistics{}})

	delta1 := inf.GetMemberStateDelta("member2")
	require.True(t, delta1.HasState)
	assert.Empty(t, inf.committedOffsets, "GetMemberStateDelta must not mutate committedOffsets before CommitOffsets is called")

	// Calling again without CommitOffsets must still report HasState == true.
	delta2 := inf.GetMemberStateDelta("member2")
	require.True(t, delta2.HasState)

	// After committing, a subsequent delta with no new updates must report HasState == false.
	delta2.CommitOffsets()
	delta3 := inf.GetMemberStateDelta("member2")
	assert.False(t, delta3.HasState)
	assert.Empty(t, delta3.State.Members)
}

func TestGossipActor_RejectsUnknownMemberAndForgedTopology(t *testing.T) {
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	cfg := Configure("test-cluster", nil, nil, remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := New(sys, cfg)

	ga := NewGossipActor(time.Second, sys.ID, c.GetBlockedMembers, 3, 10, sys)
	pid := sys.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return ga }))
	defer func() { _ = sys.Root.StopFuture(pid).Wait() }()

	anyVal, err := anypb.New(wrapperspb.String("forged"))
	require.NoError(t, err)

	// GossipRequest from an unknown member must NOT merge state.
	reply, err := sys.Root.RequestFuture(pid, &GossipRequest{
		FromMemberId: "unknown-attacker",
		State: &GossipState{
			Members: map[string]*GossipMemberState{
				"victim": {
					Values: map[string]*GossipKeyValue{
						"left": {SequenceNumber: 1, Value: anyVal},
					},
				},
			},
		},
	}, time.Second).Result()
	require.NoError(t, err)
	require.True(t, reply.(*GossipResponse).Rejected)

	req := NewGetGossipStateRequest("left")
	res, err := sys.Root.RequestFuture(pid, &req, time.Second).Result()
	require.NoError(t, err)
	stateResp := res.(*GetGossipStateResponse)
	assert.Empty(t, stateResp.State, "unknown member must not inject gossip state")

	// Raw *ClusterTopology sent directly must be ignored by GossipActor.
	sys.Root.Send(pid, &ClusterTopology{
		Members: []*Member{{Id: "fake-member", Host: "10.0.0.99", Port: 9999}},
	})
	topReq := NewGetGossipStateRequest(TopologyKey)
	res, err = sys.Root.RequestFuture(pid, &topReq, time.Second).Result()
	require.NoError(t, err)
	assert.Empty(t, res.(*GetGossipStateResponse).State, "forged raw ClusterTopology must be ignored")

	// Local wrapped topology must be accepted.
	sys.Root.Send(pid, localClusterTopology{
		ClusterTopology: &ClusterTopology{
			Members: []*Member{{Id: sys.ID, Host: "127.0.0.1", Port: 8080}},
		},
	})
	res, err = sys.Root.RequestFuture(pid, &topReq, time.Second).Result()
	require.NoError(t, err)
	assert.Contains(t, res.(*GetGossipStateResponse).State, sys.ID)
}

func TestMemberList_NeverBlocksSelfFromGossipTopology(t *testing.T) {
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	cfg := Configure("test-cluster", nil, nil, remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := New(sys, cfg)

	defer c.MemberList.stopMemberList()

	topAny, err := anypb.New(&ClusterTopology{
		Blocked: []string{sys.ID, "other-dead-member"},
	})
	require.NoError(t, err)

	sys.EventStream.Publish(&GossipUpdate{
		MemberID: "peer-1",
		Key:      TopologyKey,
		Value:    topAny,
	})

	assert.False(t, c.Remote.BlockList().IsBlocked(sys.ID), "MemberList must never block its own ActorSystem.ID")
	assert.True(t, c.Remote.BlockList().IsBlocked("other-dead-member"))
}

func TestGossipPreservesInFlightValuesAndDottedIDs(t *testing.T) {
	inf := newInformer("c", nil, 2, 10, slog.Default())
	inf.SetState("key", wrapperspb.String("before"))
	first := inf.GetMemberStateDelta("a.b")
	inf.SetState("key", wrapperspb.String("after"))
	var value wrapperspb.StringValue
	require.NoError(t, first.State.Members["c"].Values["key"].Value.UnmarshalTo(&value))
	require.Equal(t, "before", value.Value)
	require.Equal(t, int64(1), first.State.Members["c"].Values["key"].SequenceNumber)
	first.CommitOffsets()
	// ("a.b", "c") and ("a", "b.c") used to share the same watermark.
	peer := newInformer("b.c", nil, 2, 10, slog.Default())
	peer.SetState("key", wrapperspb.String("peer"))
	inf.ReceiveState(peer.GetMemberStateDelta("c").State)
	require.Contains(t, inf.GetMemberStateDelta("a").State.Members, "b.c")
	require.True(t, inf.GetMemberStateDelta("a.b").HasState)
}

func TestMemberListPublishesInOrderDuringConcurrentUpdates(t *testing.T) {
	c := newClusterForTest(t.Name(), nil)
	t.Cleanup(c.ActorSystem.Shutdown)
	self := &Member{Id: c.ActorSystem.ID, Host: "127.0.0.1", Port: 8080}
	old := &Member{Id: "old", Host: "127.0.0.1", Port: 8081}
	next := &Member{Id: "next", Host: "127.0.0.1", Port: 8082}
	c.MemberList.UpdateClusterTopology(Members{self, old})
	paused, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	events := make(chan int, 2)
	sub := c.ActorSystem.EventStream.Subscribe(func(event any) {
		switch change := event.(type) {
		case *remote.EndpointTerminatedEvent:
			close(paused)
			select {
			case <-resume:
			case <-t.Context().Done():
			}
		case *ClusterTopology:
			c.MemberList.GetActivatorMember("kind", "")
			events <- len(change.Members)
		}
	})
	defer c.ActorSystem.EventStream.Unsubscribe(sub)
	go func() {
		c.MemberList.UpdateClusterTopology(Members{self})
		close(done)
	}()
	select {
	case <-paused:
	case <-time.After(5 * time.Second):
		t.Fatal("termination event missing")
	}
	second := make(chan struct{})
	go func() {
		c.MemberList.UpdateClusterTopology(Members{self, next})
		close(second)
	}()
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		close(resume)
		t.Fatal("subscriber blocked the next update")
	}
	close(resume)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("publisher did not drain pending topology changes")
	}
	require.Len(t, events, 2)
	require.Equal(t, 1, <-events)
	require.Equal(t, c.MemberList.Length(), <-events)
	require.True(t, c.MemberList.ContainsMemberID(next.Id))
}

func TestGossipProviderIdentityAndLateDiscovery(t *testing.T) {
	for _, provider := range []string{"standard", "etcd", "zk"} {
		t.Run(provider, func(t *testing.T) {
			start := func() (*Cluster, *Member) {
				c := newClusterForTest("test", nil)
				c.Config.GossipInterval = time.Hour
				c.Config.GossipRequestTimeout = 5 * time.Second
				c.Remote.Start()
				t.Cleanup(c.ActorSystem.Shutdown)
				t.Cleanup(func() { c.Remote.Shutdown(true) })
				require.NoError(t, c.Gossip.StartGossiping())
				t.Cleanup(c.Gossip.Shutdown)
				host, port, err := c.ActorSystem.GetHostPort()
				require.NoError(t, err)
				id := c.ActorSystem.ID
				switch provider {
				case "etcd":
					id = "test@" + id
				case "zk":
					id = "test@" + c.ActorSystem.Address()
				}
				return c, &Member{Id: id, Host: host, Port: int32(port)}
			}
			sender, self := start()
			receiver, peer := start()
			require.NoError(t, sender.Gossip.SetStateRequest("orders", wrapperspb.String("ready")))
			sender.MemberList.UpdateClusterTopology(Members{self, peer})
			receiver.MemberList.UpdateClusterTopology(Members{peer})

			// A request before discovery must leave the value eligible for retry.
			states, err := sender.Gossip.GetState("orders")
			require.NoError(t, err)
			require.Contains(t, states, self.Id)
			request := &gossip.GossipRequest{MemberId: self.Id, State: &GossipState{Members: map[string]*GossipMemberState{
				self.Id: {Values: map[string]*GossipKeyValue{"orders": states[self.Id]}},
			}}}
			target := actor.NewPID(peer.Address(), DefaultGossipActorName)
			reply, err := sender.ActorSystem.Root.RequestFuture(target, request, 5*time.Second).Result()
			require.NoError(t, err)
			require.True(t, reply.(*gossip.GossipResponse).Rejected)
			state, err := receiver.Gossip.GetState("orders")
			require.NoError(t, err)
			require.Empty(t, state)

			receiver.MemberList.UpdateClusterTopology(Members{peer, self})
			updates := make(chan *GossipUpdate, 1)
			sub := receiver.ActorSystem.EventStream.Subscribe(func(event any) {
				if update, ok := event.(*GossipUpdate); ok && update.Key == "orders" {
					updates <- update
				}
			})
			defer receiver.ActorSystem.EventStream.Unsubscribe(sub)
			sender.Gossip.SendState()
			select {
			case update := <-updates:
				require.Equal(t, self.Id, update.MemberID)
				var value wrapperspb.StringValue
				require.NoError(t, update.Value.UnmarshalTo(&value))
				require.Equal(t, "ready", value.Value)
			case <-time.After(5 * time.Second):
				t.Fatal("value was lost after discovery")
			}
			receiver.MemberList.UpdateClusterTopology(Members{self})
			require.False(t, receiver.Remote.BlockList().IsBlocked(peer.Id), "local departure must not block self")
		})
	}
}
