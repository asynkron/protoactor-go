package cluster

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPubSubDeliveryDispatchesWhileSubscriberIsBusy(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	root := system.Root
	delivery := root.Spawn(actor.PropsFromProducer(func() actor.Actor {
		return NewPubSubMemberDeliveryActor(10*time.Second, system.Logger())
	}))
	t.Cleanup(func() { root.Stop(delivery) })

	slowStarted := make(chan struct{}, 1)
	release := make(chan struct{})
	slow := root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(*wrapperspb.StringValue); ok {
			slowStarted <- struct{}{}
			<-release
		}
	}))
	t.Cleanup(func() { root.Stop(slow) })
	t.Cleanup(func() { close(release) })

	fastMessages := make(chan string, 3)
	fast := root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if msg, ok := ctx.Message().(*wrapperspb.StringValue); ok {
			fastMessages <- msg.Value
		}
	}))
	t.Cleanup(func() { root.Stop(fast) })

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
	select {
	case <-slowStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("slow subscriber did not receive the first batch")
	}

	send(fast, "first", "second")
	send(fast, "third")
	for _, value := range []string{"first", "second", "third"} {
		select {
		case delivered := <-fastMessages:
			require.Equal(t, value, delivered)
		case <-time.After(3 * time.Second):
			t.Fatalf("fast subscriber did not receive %q while the slow subscriber was waiting", value)
		}
	}
}
