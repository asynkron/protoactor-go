package cluster

import (
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPubSubDeliveryFailurePersistsCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// This case owns delivery failures, not dead-letter log rate policy.
		// Keep real dead-letter responses without a logging ticker that can
		// outlive the synctest bubble after the slow subscriber's late reply.
		system := actor.NewActorSystem(actor.WithDeadLetterThrottleInterval(0))
		remoteConfig := remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000"))
		node := New(system, Configure(t.Name(), nil, nil, remoteConfig))
		root := system.Root
		t.Cleanup(system.Shutdown)
		store := &pubsubSubscriptionStore{}
		topic := root.Spawn(WithClusterIdentity(actor.PropsFromProducer(func() actor.Actor {
			topic := NewTopicActor(store, slog.Default())
			topic.shouldThrottle = func() actor.Valve { return actor.Closed }
			return topic
		}), NewClusterIdentity("failures", TopicActorKind)))
		t.Cleanup(func() { require.NoError(t, root.StopFuture(topic).Wait()) })
		node.PidCache.Set("failures", TopicActorKind, topic)
		delivery := root.Spawn(actor.PropsFromProducer(func() actor.Actor {
			delivery := NewPubSubMemberDeliveryActor(time.Minute, slog.Default())
			delivery.shouldThrottle = func() actor.Valve { return actor.Closed }
			return delivery
		}))
		t.Cleanup(func() { require.NoError(t, root.StopFuture(delivery).Wait()) })

		release := make(chan struct{})
		slow := root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
			if _, ok := ctx.Message().(*wrapperspb.StringValue); ok {
				<-release
			}
		}))
		t.Cleanup(func() { require.NoError(t, root.StopFuture(slow).Wait()) })
		unblock := sync.OnceFunc(func() { close(release) })
		t.Cleanup(unblock)

		dead := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID(system.Address(), "missing")}}
		timedOut := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: slow}}
		virtual := &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: NewClusterIdentity("virtual", "kind")}}
		for _, subscriber := range []*SubscriberIdentity{dead, timedOut, virtual} {
			response, err := root.RequestFuture(topic, &SubscribeRequest{Subscriber: subscriber}, time.Hour).Result()
			require.NoError(t, err)
			require.IsType(t, &SubscribeResponse{}, response)
		}
		root.Send(delivery, &DeliverBatchRequest{
			Topic:       "failures",
			PubSubBatch: &PubSubBatch{Envelopes: []proto.Message{wrapperspb.String("item")}},
			Subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{dead, timedOut}},
		})
		synctest.Wait()
		time.Sleep(time.Minute) // Exercise the configured subscriber timeout in virtual time.
		synctest.Wait()
		require.ElementsMatch(t, []*SubscriberIdentity{timedOut, virtual}, store.subscribers.GetSubscribers())
		unblock()
		synctest.Wait()
	})
}
