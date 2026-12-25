package cluster

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPubSubDeliveryDispatchesWhileSubscriberIsBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := actor.NewActorSystem()
		t.Cleanup(system.Shutdown)
		root := system.Root
		delivery := root.Spawn(actor.PropsFromProducer(func() actor.Actor {
			return NewPubSubMemberDeliveryActor(time.Hour, system.Logger())
		}))
		t.Cleanup(func() { require.NoError(t, root.StopFuture(delivery).Wait()) })

		slowStarted := make(chan struct{}, 1)
		release := make(chan struct{})
		slow := root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
			if _, ok := ctx.Message().(*wrapperspb.StringValue); ok {
				slowStarted <- struct{}{}
				<-release
			}
		}))
		t.Cleanup(func() { require.NoError(t, root.StopFuture(slow).Wait()) })
		unblock := sync.OnceFunc(func() { close(release) })
		t.Cleanup(unblock)

		fastMessages := make(chan string, 3)
		fast := root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
			if msg, ok := ctx.Message().(*wrapperspb.StringValue); ok {
				fastMessages <- msg.Value
			}
		}))
		t.Cleanup(func() { require.NoError(t, root.StopFuture(fast).Wait()) })

		send := func(target *actor.PID, values ...string) {
			envelopes := make([]proto.Message, 0, len(values))
			for _, value := range values {
				envelopes = append(envelopes, wrapperspb.String(value))
			}
			root.Send(delivery, &DeliverBatchRequest{
				PubSubBatch: &PubSubBatch{Envelopes: envelopes},
				Subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{
					{Identity: &SubscriberIdentity_Pid{Pid: target}},
				}},
			})
		}

		send(slow, "blocked")
		synctest.Wait()
		select {
		case <-slowStarted:
		default:
			t.Fatal("slow subscriber did not receive the first batch")
		}

		send(fast, "first", "second")
		send(fast, "third")
		// Quiescence keeps the slow acknowledgement pending without advancing
		// its timeout. Observe dispatch and order, not elapsed execution speed.
		synctest.Wait()
		for _, value := range []string{"first", "second", "third"} {
			select {
			case delivered := <-fastMessages:
				require.Equal(t, value, delivered)
			default:
				t.Fatalf("fast subscriber did not receive %q while the slow subscriber was waiting", value)
			}
		}
		unblock()
		synctest.Wait()
	})
}
