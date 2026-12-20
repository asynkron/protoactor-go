package cluster

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/gofun/set"
	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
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
	cfg := Configure("test-cluster", nil, nil, remote.Configure("127.0.0.1", 0))
	c := New(sys, cfg)
	c.Remote = remote.NewRemote(sys, cfg.RemoteConfig)

	ga := NewGossipActor(time.Second, sys.ID, c.GetBlockedMembers, 3, 10, sys)
	pid := sys.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return ga }))
	defer func() { _ = sys.Root.StopFuture(pid).Wait() }()

	anyVal, err := anypb.New(wrapperspb.String("forged"))
	require.NoError(t, err)

	// GossipRequest from an unknown member must NOT merge state.
	_, err = sys.Root.RequestFuture(pid, &GossipRequest{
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
		topology: &ClusterTopology{
			Members: []*Member{{Id: sys.ID, Host: "127.0.0.1", Port: 8080}},
		},
	})
	res, err = sys.Root.RequestFuture(pid, &topReq, time.Second).Result()
	require.NoError(t, err)
	assert.Contains(t, res.(*GetGossipStateResponse).State, sys.ID)
}

func TestMemberList_NeverBlocksSelfFromGossipTopology(t *testing.T) {
	sys := actor.NewActorSystem()
	cfg := Configure("test-cluster", nil, nil, remote.Configure("127.0.0.1", 0))
	c := New(sys, cfg)
	c.Remote = remote.NewRemote(sys, cfg.RemoteConfig)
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

type recordingSubscriberStore struct {
	mu   sync.Mutex
	subs map[string]*Subscribers
}

func (s *recordingSubscriberStore) Get(_ context.Context, key string) (*Subscribers, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs == nil {
		return &Subscribers{}, nil
	}
	if v, ok := s.subs[key]; ok {
		return v, nil
	}
	return &Subscribers{}, nil
}

func (s *recordingSubscriberStore) Set(_ context.Context, key string, value *Subscribers) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs == nil {
		s.subs = make(map[string]*Subscribers)
	}
	s.subs[key] = value
	return nil
}

func (s *recordingSubscriberStore) Clear(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subs, key)
	return nil
}

func TestPubSub_NilInputsAndSSRFGuardsDoNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	cfg := Configure("test-cluster", nil, nil, remote.Configure("127.0.0.1", 0))
	c := New(sys, cfg)
	c.Remote = remote.NewRemote(sys, cfg.RemoteConfig)
	sys.ProcessRegistry.Address = "127.0.0.1:8080"
	c.MemberList.UpdateClusterTopology(Members{
		{Id: sys.ID, Host: "127.0.0.1", Port: 8080},
	})

	store := &recordingSubscriberStore{}
	topicProps := WithClusterIdentity(
		actor.PropsFromProducer(func() actor.Actor {
			return NewTopicActor(store, sys.Logger())
		}),
		NewClusterIdentity("orders", TopicActorKind),
	)
	topicPID := sys.Root.Spawn(topicProps)
	defer func() { _ = sys.Root.StopFuture(topicPID).Wait() }()

	// Nil subscriber requests must not panic.
	_, err := sys.Root.RequestFuture(topicPID, &SubscribeRequest{Subscriber: nil}, time.Second).Result()
	require.NoError(t, err)
	_, err = sys.Root.RequestFuture(topicPID, &UnsubscribeRequest{Subscriber: nil}, time.Second).Result()
	require.NoError(t, err)

	// Subscribing a PID pointing to an unknown address must be rejected when MemberList has active members.
	_, err = sys.Root.RequestFuture(topicPID, &SubscribeRequest{
		Subscriber: &SubscriberIdentity{
			Identity: &SubscriberIdentity_Pid{
				Pid: actor.NewPID("169.254.169.254:80", "metadata"),
			},
		},
	}, time.Second).Result()
	require.NoError(t, err)
	saved, err := store.Get(context.Background(), "orders")
	require.NoError(t, err)
	assert.Empty(t, saved.Subscribers, "SSRF PID subscriber from unknown member must not be persisted")

	// Subscribing a valid local member PID must succeed and survive a forged raw *ClusterTopology.
	validSub := &SubscriberIdentity{
		Identity: &SubscriberIdentity_Pid{
			Pid: actor.NewPID("127.0.0.1:8080", "valid-sub"),
		},
	}
	_, err = sys.Root.RequestFuture(topicPID, &SubscribeRequest{Subscriber: validSub}, time.Second).Result()
	require.NoError(t, err)
	saved, err = store.Get(context.Background(), "orders")
	require.NoError(t, err)
	require.Len(t, saved.Subscribers, 1)

	// Initialize with 1ns idle timeout must be clamped (>= 1s) so actor stays alive.
	_, err = sys.Root.RequestFuture(topicPID, &Initialize{
		IdleTimeout: durationpb.New(time.Nanosecond),
	}, time.Second).Result()
	require.NoError(t, err)
	time.Sleep(30 * time.Millisecond)
	_, err = sys.Root.RequestFuture(topicPID, &PubSubBatch{}, time.Second).Result()
	require.NoError(t, err, "TopicActor must not be killed immediately by 1ns IdleTimeout")

	// Forged raw *ClusterTopology claiming our member left must be ignored; validSub must remain subscribed.
	sys.Root.Send(topicPID, &ClusterTopology{Left: []*Member{{Id: sys.ID, Host: "127.0.0.1", Port: 8080}}})
	_, err = sys.Root.RequestFuture(topicPID, &PubSubBatch{}, time.Second).Result()
	require.NoError(t, err)
	saved, err = store.Get(context.Background(), "orders")
	require.NoError(t, err)
	assert.Len(t, saved.Subscribers, 1, "forged raw ClusterTopology must not evict valid subscribers")

	// PubSubMemberDeliveryActor must directly refuse non-local PIDs and handle nil requests safely.
	deliveryActor := NewPubSubMemberDeliveryActor(time.Second, sys.Logger())
	checkDone := make(chan actor.Future, 1)
	deliveryPID := sys.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		switch ctx.Message().(type) {
		case string:
			checkDone <- deliveryActor.DeliverToPid(ctx, &PubSubAutoRespondBatch{}, actor.NewPID("10.99.99.99:9999", "victim"))
		default:
			deliveryActor.Receive(ctx)
		}
	}))
	defer func() { _ = sys.Root.StopFuture(deliveryPID).Wait() }()

	sys.Root.Send(deliveryPID, &DeliverBatchRequest{})
	sys.Root.Send(deliveryPID, "check-nonlocal")
	select {
	case fut := <-checkDone:
		assert.Nil(t, fut, "DeliverToPid must return nil for non-local PID addresses")
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for delivery actor check")
	}
}

func TestPidCache_NoDelimiterCollision(t *testing.T) {
	t.Parallel()

	cache := NewPidCache()
	pid1 := actor.NewPID("host1:8080", "p1")
	pid2 := actor.NewPID("host2:8080", "p2")

	cache.Set("a.b", "c", pid1)
	cache.Set("a", "b.c", pid2)

	got1, ok1 := cache.Get("a.b", "c")
	got2, ok2 := cache.Get("a", "b.c")
	require.True(t, ok1)
	require.True(t, ok2)
	assert.True(t, pid1.Equal(got1))
	assert.True(t, pid2.Equal(got2))

	// Nil member must not panic.
	assert.NotPanics(t, func() {
		cache.RemoveByMember(nil)
	})
}

type staticMemberStrategy struct {
	members Members
}

func (s *staticMemberStrategy) GetAllMembers() Members     { return s.members }
func (s *staticMemberStrategy) AddMember(*Member)             {}
func (s *staticMemberStrategy) UpdateMemberState(*Member)     {}
func (s *staticMemberStrategy) RemoveMember(*Member)          {}
func (s *staticMemberStrategy) GetPartition(string) string    { return "" }
func (s *staticMemberStrategy) GetActivator(string) string    { return "" }

func TestSimpleRoundRobin_NoNegativeOverflow(t *testing.T) {
	t.Parallel()

	rr := NewSimpleRoundRobin(&staticMemberStrategy{
		members: []*Member{
			{Id: "m1", Host: "127.0.0.1", Port: 8001},
			{Id: "m2", Host: "127.0.0.1", Port: 8002},
		},
	})
	rr.val.Store(math.MaxInt32)

	assert.NotPanics(t, func() {
		for i := 0; i < 10; i++ {
			addr := rr.GetByRoundRobin()
			assert.NotEmpty(t, addr)
		}
	})
}
