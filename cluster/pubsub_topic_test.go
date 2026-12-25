package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPubSubClientDelivery(t *testing.T) {
	const topic = "orders"
	member := newClusterForTest(t.Name(), newInmemoryProvider())
	member.StartMember()
	t.Cleanup(func() { member.Shutdown(false) })
	client := newClusterForTest(t.Name(), newInmemoryProvider())
	client.StartClient()
	t.Cleanup(func() { client.Shutdown(false) })
	require.Empty(t, member.memberIDAt(client.ActorSystem.Address()))

	// Bypass provider discovery only. Use a fresh PID so all requests, replies
	// and delivery batches cross the network between the two actor systems.
	target := member.Get(topic, TopicActorKind)
	require.NotNil(t, target)
	client.PidCache.Set(topic, TopicActorKind, actor.NewPID(target.Address, target.Id))
	deliveries := make(chan string, 8)
	subscriber := client.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if message, ok := ctx.Message().(*wrapperspb.StringValue); ok {
			deliveries <- message.Value
		}
	}))
	defer client.ActorSystem.Root.Stop(subscriber)
	rejected, err := client.SubscribeByPid(topic, actor.NewPID("unknown:1234", "other"))
	require.Nil(t, rejected)
	require.ErrorAs(t, err, new(*GrainErrorResponse))
	subscribe := func() {
		reply, err := client.SubscribeByPid(topic, subscriber)
		require.NoError(t, err)
		require.NotNil(t, reply)
	}
	publish := func(value string) {
		reply, err := client.Publisher().Publish(t.Context(), topic, wrapperspb.String(value))
		require.NoError(t, err)
		require.Equal(t, PublishStatus_Ok, reply.Status)
	}
	expect := func(value string) {
		select {
		case got := <-deliveries:
			require.Equal(t, value, got)
		case <-time.After(5 * time.Second):
			t.Fatalf("missing delivery of %q", value)
		}
	}
	subscribe()
	subscribe()
	publish("first")
	expect("first")
	_, err = client.UnsubscribeByPid(topic, subscriber)
	require.NoError(t, err)
	publish("unsubscribed")
	// The next delivery takes the same ordered path, avoiding a sleep to
	// assert that neither a duplicate nor the skipped message was sent.
	subscribe()
	publish("last")
	expect("last")
}

func TestTopicPreservesSubscriptionsOnStoreFailure(t *testing.T) {
	pid := actor.NewPID("client:1", "worker")
	saved := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: pid}}
	store := &pubsubSubscriptionStore{subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{saved}}}
	topic := NewTopicActor(store, slog.Default())
	ctx := &pubsubTopicContext{sender: pid, logger: slog.Default()}
	request := func(msg any) any {
		ctx.message, ctx.response = msg, nil
		topic.Receive(ctx)
		return ctx.response
	}
	for _, invalid := range []any{&SubscribeRequest{}, &UnsubscribeRequest{}, &SubscribeRequest{Subscriber: &SubscriberIdentity{}}} {
		require.IsType(t, &GrainErrorResponse{}, request(invalid))
	}
	other := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID(pid.Address, "other")}}
	store.readErr = errors.New("unavailable")
	require.IsType(t, &GrainErrorResponse{}, request(&SubscribeRequest{Subscriber: other}))
	require.IsType(t, &NotifyAboutFailingSubscribersResponse{}, request(&NotifyAboutFailingSubscribersRequest{
		InvalidDeliveries: []*SubscriberDeliveryReport{{Subscriber: other, Status: DeliveryStatus_SubscriberNoLongerReachable}},
	}))
	require.Equal(t, PublishStatus_Failed, request(&PubSubBatch{}).(*PublishResponse).Status)
	require.Len(t, store.subscribers.Subscribers, 1)
	store.readErr = nil
	store.writeErr = errors.New("unavailable")
	require.IsType(t, &GrainErrorResponse{}, request(&SubscribeRequest{Subscriber: other}))
	require.IsType(t, &GrainErrorResponse{}, request(&UnsubscribeRequest{Subscriber: saved}))
	store.writeErr = nil
	require.IsType(t, &SubscribeResponse{}, request(&SubscribeRequest{Subscriber: other}))
	require.ElementsMatch(t, []*SubscriberIdentity{saved, other}, store.subscribers.Subscribers)
	require.IsType(t, &UnsubscribeResponse{}, request(&UnsubscribeRequest{Subscriber: saved}))
	require.Equal(t, []*SubscriberIdentity{other}, store.subscribers.Subscribers)
}

func TestPublisherReportsRejectedBatches(t *testing.T) {
	c := newClusterForTest(t.Name(), nil)
	t.Cleanup(c.ActorSystem.Shutdown)
	topic := c.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(*PubSubBatch); ok {
			ctx.Respond(&PublishResponse{Status: PublishStatus_Failed})
		}
	}))
	defer c.ActorSystem.Root.Stop(topic)
	c.PidCache.Set("orders", TopicActorKind, topic)
	reply, err := c.Publisher().Publish(t.Context(), "orders", wrapperspb.String("item"))
	require.ErrorIs(t, err, &GrainErrorResponse{Reason: ErrorReason_UNAVAILABLE})
	require.Equal(t, PublishStatus_Failed, reply.Status)
	reply, err = c.Publisher().Publish(t.Context(), "orders", (*wrapperspb.StringValue)(nil))
	require.ErrorIs(t, err, &GrainErrorResponse{Reason: ErrorReason_INVALID_ARGUMENT})
	require.Nil(t, reply)
}

func TestTopicDeliveryFailureLoggingAndCleanup(t *testing.T) {
	for _, open := range []bool{false, true} {
		name := "throttled"
		if open {
			name = "one-log-allowed"
		}
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&output, nil))
			store := &pubsubSubscriptionStore{}
			topic := NewTopicActor(store, logger)
			// One deterministic log permit; empty reports must not consume it.
			topic.shouldThrottle = func() actor.Valve {
				if open {
					open = false
					return actor.Open
				}
				return actor.Closed
			}
			ctx := &pubsubTopicContext{logger: logger}
			unreachable := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("departed", "dead")}}
			timedOut := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: actor.NewPID("current", "slow")}}
			virtual := &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: NewClusterIdentity("virtual", "kind")}}
			for _, subscriber := range []*SubscriberIdentity{unreachable, timedOut, virtual} {
				ctx.sender = subscriber.GetPid()
				ctx.message = &SubscribeRequest{Subscriber: subscriber}
				topic.Receive(ctx)
			}
			ctx.message = &NotifyAboutFailingSubscribersRequest{}
			topic.Receive(ctx)
			require.Empty(t, output.String(), "empty failure reports should not log")

			// A timeout and a virtual identity remain subscribed even when a PID
			// is removed. Persistence must happen regardless of the logging valve.
			ctx.message = &NotifyAboutFailingSubscribersRequest{InvalidDeliveries: []*SubscriberDeliveryReport{
				{Subscriber: timedOut, Status: DeliveryStatus_Timeout},
				{Subscriber: virtual, Status: DeliveryStatus_SubscriberNoLongerReachable},
			}}
			topic.Receive(ctx)
			if name == "one-log-allowed" {
				var record map[string]any
				require.NoError(t, json.Unmarshal(output.Bytes(), &record))
				require.Equal(t, "ERROR", record["level"])
				require.NotEmpty(t, record["msg"])
				require.Equal(t, []any{timedOut.String(), virtual.String()}, record["subscribers"])
			} else {
				require.Empty(t, output.String())
			}
			output.Reset()
			ctx.sender = actor.NewPID("unrelated", "reporter")
			ctx.message = &NotifyAboutFailingSubscribersRequest{InvalidDeliveries: []*SubscriberDeliveryReport{
				{Subscriber: unreachable, Status: DeliveryStatus_SubscriberNoLongerReachable},
			}}
			topic.Receive(ctx)
			require.ElementsMatch(t, []*SubscriberIdentity{unreachable, timedOut, virtual}, store.subscribers.Subscribers,
				"a report from another address must not remove the PID")
			ctx.sender = unreachable.GetPid()
			ctx.message = &NotifyAboutFailingSubscribersRequest{InvalidDeliveries: []*SubscriberDeliveryReport{
				{Subscriber: unreachable, Status: DeliveryStatus_SubscriberNoLongerReachable},
			}}
			topic.Receive(ctx)
			require.IsType(t, &NotifyAboutFailingSubscribersResponse{}, ctx.response)
			require.Empty(t, output.String(), "exhausted throttle should suppress further failures")
			saved, err := store.Get(context.Background(), "")
			require.NoError(t, err)
			require.ElementsMatch(t, []*SubscriberIdentity{timedOut, virtual}, saved.Subscribers)
		})
	}
}

// Only the actor-context operations owned by subscription notifications are used.
type pubsubTopicContext struct {
	actor.Context
	sender   *actor.PID
	logger   *slog.Logger
	message  any
	response any
}

func (c *pubsubTopicContext) Sender() *actor.PID   { return c.sender }
func (c *pubsubTopicContext) Logger() *slog.Logger { return c.logger }
func (c *pubsubTopicContext) Message() any         { return c.message }
func (c *pubsubTopicContext) Respond(message any)  { c.response = message }

type pubsubSubscriptionStore struct {
	subscribers       *Subscribers
	readErr, writeErr error
}

func (s *pubsubSubscriptionStore) Set(_ context.Context, _ string, subscribers *Subscribers) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.subscribers = subscribers
	return nil
}

func (s *pubsubSubscriptionStore) Get(context.Context, string) (*Subscribers, error) {
	return s.subscribers, s.readErr
}

func (s *pubsubSubscriptionStore) Clear(context.Context, string) error {
	s.subscribers = nil
	return nil
}
