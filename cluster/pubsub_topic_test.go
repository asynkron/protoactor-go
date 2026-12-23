package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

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
	logger   *slog.Logger
	message  any
	response any
}

func (c *pubsubTopicContext) Logger() *slog.Logger { return c.logger }
func (c *pubsubTopicContext) Message() any         { return c.message }
func (c *pubsubTopicContext) Respond(message any)  { c.response = message }

type pubsubSubscriptionStore struct{ subscribers *Subscribers }

func (s *pubsubSubscriptionStore) Set(_ context.Context, _ string, subscribers *Subscribers) error {
	s.subscribers = subscribers
	return nil
}

func (s *pubsubSubscriptionStore) Get(context.Context, string) (*Subscribers, error) {
	return s.subscribers, nil
}

func (s *pubsubSubscriptionStore) Clear(context.Context, string) error {
	s.subscribers = nil
	return nil
}
