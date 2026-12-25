package cluster

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

type disconnectStore struct {
	mu    sync.Mutex
	state *Subscribers
}

func (s *disconnectStore) Get(context.Context, string) (*Subscribers, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, nil
}

func (s *disconnectStore) Set(_ context.Context, _ string, value *Subscribers) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = value
	return nil
}

func (s *disconnectStore) Clear(context.Context, string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = nil
	return nil
}

func TestTopicPrunesDisconnectedClient(t *testing.T) {
	member := newClusterForTest(t.Name(), newInmemoryProvider())
	member.StartMember()
	t.Cleanup(func() { member.Shutdown(false) })
	client := newClusterForTest(t.Name(), newInmemoryProvider())
	client.StartClient()
	clientStopped := false
	t.Cleanup(func() {
		if !clientStopped {
			client.Shutdown(false)
		}
	})

	store := &disconnectStore{}
	props := WithClusterIdentity(actor.PropsFromProducer(func() actor.Actor { return NewTopicActor(store, slog.Default()) }), NewClusterIdentity("disconnect", TopicActorKind))
	topic := member.ActorSystem.Root.Spawn(props)
	t.Cleanup(func() { member.ActorSystem.Root.Stop(topic) })
	remoteTopic := actor.NewPID(topic.Address, topic.Id)
	for _, id := range []string{"first", "second"} {
		pid := actor.NewPID(client.ActorSystem.Address(), id)
		response, err := client.ActorSystem.Root.RequestFuture(remoteTopic, &SubscribeRequest{Subscriber: &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: pid}}}, 5*time.Second).Result()
		require.NoError(t, err)
		require.IsType(t, &SubscribeResponse{}, response)
	}
	virtual := &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: NewClusterIdentity("virtual", "kind")}}
	response, err := client.ActorSystem.Root.RequestFuture(remoteTopic, &SubscribeRequest{Subscriber: virtual}, 5*time.Second).Result()
	require.NoError(t, err)
	require.IsType(t, &SubscribeResponse{}, response)
	client.Shutdown(false)
	clientStopped = true
	require.Eventually(t, func() bool {
		state, _ := store.Get(context.Background(), "disconnect")
		return len(state.GetSubscribers()) == 1 && state.Subscribers[0].GetClusterIdentity() != nil
	}, 15*time.Second, 20*time.Millisecond)
}

func TestTopicDisconnectPersistsOnlyWatchedAddress(t *testing.T) {
	left := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("left:1", "a")}}
	other := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("other:1", "b")}}
	virtual := &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: NewClusterIdentity("left:1", "kind")}}
	store := &pubsubSubscriptionStore{subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{left, other, virtual}}}
	topic := NewTopicActor(store, slog.Default())
	require.True(t, topic.loadSubscriptions(slog.Default()))
	topic.watchedAddresses = map[string]struct{}{"left:1": {}}
	ctx := &pubsubTopicContext{logger: slog.Default()}
	ctx.message = &actor.Terminated{Who: actor.NewPID("left:1", PubSubDeliveryName), Why: actor.TerminatedReason_Stopped}
	topic.Receive(ctx)
	require.Len(t, store.subscribers.Subscribers, 3)
	ctx.message = &actor.Terminated{Who: actor.NewPID("other:1", PubSubDeliveryName), Why: actor.TerminatedReason_AddressTerminated}
	topic.Receive(ctx)
	require.Len(t, store.subscribers.Subscribers, 3)
	ctx.message = &actor.Terminated{Who: actor.NewPID("left:1", PubSubDeliveryName), Why: actor.TerminatedReason_AddressTerminated}
	topic.Receive(ctx)
	require.ElementsMatch(t, []*SubscriberIdentity{other, virtual}, store.subscribers.Subscribers)
}
