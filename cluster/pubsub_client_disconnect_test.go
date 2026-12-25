package cluster

import (
	"context"
	"errors"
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
	saved chan *Subscribers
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
	s.saved <- value
	return nil
}

func (s *disconnectStore) Clear(context.Context, string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = nil
	return nil
}

func TestTopicPrunesDisconnectedClient(t *testing.T) {
	for _, stopDelivery := range []bool{false, true} {
		name := "endpoint"
		if stopDelivery {
			name = "delivery-actor"
		}
		t.Run(name, func(t *testing.T) {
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

			store := &disconnectStore{saved: make(chan *Subscribers, 8)}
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
			// Each subscribe response follows its persisted write. Drain those receipts
			// before stopping the client, then wait for the cleanup's actual store write.
			for range 3 {
				<-store.saved
			}
			if stopDelivery {
				require.NoError(t, client.ActorSystem.Root.StopFuture(client.PubSub.delivery).Wait())
			} else {
				client.Shutdown(false)
				clientStopped = true
			}
			select {
			case state := <-store.saved:
				require.Len(t, state.GetSubscribers(), 1)
				require.NotNil(t, state.Subscribers[0].GetClusterIdentity())
			case <-time.After(30 * time.Second): // Harness bound for a missing endpoint signal.
				t.Fatal("client disconnect did not persist subscription cleanup")
			}
			if stopDelivery {
				// Cleanup follows the watched actor's stop, even while transport remains usable.
				response, err := client.ActorSystem.Root.RequestFuture(remoteTopic, &Initialize{}, 5*time.Second).Result()
				require.NoError(t, err)
				require.IsType(t, &Acknowledge{}, response)
			}
		})
	}
}

func TestTopicDisconnectPersistsOnlyWatchedAddress(t *testing.T) {
	for _, reason := range []actor.TerminatedReason{actor.TerminatedReason_Stopped, actor.TerminatedReason_AddressTerminated} {
		t.Run(reason.String(), func(t *testing.T) {
			left := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("left:1", "a")}}
			other := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("other:1", "b")}}
			virtual := &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: NewClusterIdentity("left:1", "kind")}}
			store := &pubsubSubscriptionStore{subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{left, other, virtual}}}
			topic := NewTopicActor(store, slog.Default())
			require.True(t, topic.loadSubscriptions(slog.Default()))
			topic.watchedAddresses = map[string]struct{}{"left:1": {}}
			ctx := &pubsubTopicContext{logger: slog.Default()}
			ctx.message = &actor.Terminated{Who: actor.NewPID("left:1", "unrelated-actor"), Why: reason}
			topic.Receive(ctx)
			require.Len(t, store.subscribers.Subscribers, 3)
			ctx.message = &actor.Terminated{Who: actor.NewPID("other:1", PubSubDeliveryName), Why: actor.TerminatedReason_AddressTerminated}
			topic.Receive(ctx)
			require.Len(t, store.subscribers.Subscribers, 3)
			ctx.message = &actor.Terminated{Who: actor.NewPID("left:1", PubSubDeliveryName), Why: reason}
			store.writeErr = errors.New("store unavailable")
			topic.Receive(ctx)
			require.ElementsMatch(t, []*SubscriberIdentity{left, other, virtual}, store.subscribers.Subscribers)
			// A later confirmed failure can retry the rolled-back cleanup.
			store.writeErr = nil
			topic.Receive(ctx)
			require.ElementsMatch(t, []*SubscriberIdentity{other, virtual}, store.subscribers.Subscribers)
		})
	}
}

func TestTopicMemberDeparturePreservesStoreRollback(t *testing.T) {
	left := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("left:1", "a")}}
	other := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("other:1", "b")}}
	virtual := &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: NewClusterIdentity("left:1", "kind")}}
	store := &pubsubSubscriptionStore{subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{left, other}}}
	topic := NewTopicActor(store, slog.Default())
	topic.shouldThrottle = func() actor.Valve { return actor.Closed }
	require.True(t, topic.loadSubscriptions(slog.Default()))
	ctx := &pubsubTopicContext{logger: slog.Default()}
	departure := localClusterTopology{&ClusterTopology{Left: []*Member{{Host: "left", Port: 1}}}}
	store.writeErr = errors.New("store unavailable")
	ctx.message = departure
	topic.Receive(ctx)
	require.ElementsMatch(t, []*SubscriberIdentity{left, other}, store.subscribers.Subscribers)

	// A later successful subscription must still persist the rolled-back PID.
	// This observes rollback through the topic's next write, not its map layout.
	store.writeErr = nil
	ctx.message = &SubscribeRequest{Subscriber: virtual}
	topic.Receive(ctx)
	require.IsType(t, &SubscribeResponse{}, ctx.response)
	require.ElementsMatch(t, []*SubscriberIdentity{left, other, virtual}, store.subscribers.Subscribers)
	ctx.message = departure
	topic.Receive(ctx)
	require.ElementsMatch(t, []*SubscriberIdentity{other, virtual}, store.subscribers.Subscribers)
}
