package cluster

import (
	"context"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPubSubPublisherStopsWaiting(t *testing.T) {
	const topic = "orders"
	for _, test := range []struct {
		name     string
		call     func(context.Context, Publisher) error
		deadline bool
	}{
		{
			name: "initialize cancellation",
			call: func(ctx context.Context, publisher Publisher) error {
				_, err := publisher.Initialize(ctx, topic, PublisherConfig{})
				return err
			},
		},
		{
			name: "publish cancellation",
			call: func(ctx context.Context, publisher Publisher) error {
				_, err := publisher.Publish(ctx, topic, wrapperspb.String("item"))
				return err
			},
		},
		{
			name:     "publish deadline",
			deadline: true,
			call: func(ctx context.Context, publisher Publisher) error {
				_, err := publisher.Publish(ctx, topic, wrapperspb.String("item"))
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := newClusterForTest(t.Name(), nil)
			node.Config.RequestTimeoutTime = 10 * time.Second
			t.Cleanup(node.ActorSystem.Shutdown)
			received := make(chan struct{}, 1)
			pid := node.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				switch ctx.Message().(type) {
				case *Initialize, *PubSubBatch:
					received <- struct{}{}
				}
			}))
			t.Cleanup(func() { node.ActorSystem.Root.Stop(pid) })
			node.PidCache.Set(topic, TopicActorKind, pid)

			var ctx context.Context
			var cancel context.CancelFunc
			wantErr := context.Canceled
			if test.deadline {
				ctx, cancel = context.WithTimeout(t.Context(), time.Second)
				wantErr = context.DeadlineExceeded
			} else {
				ctx, cancel = context.WithCancel(t.Context())
			}
			defer cancel()
			completed := make(chan error, 1)
			go func() { completed <- test.call(ctx, node.Publisher()) }()

			select {
			case <-received:
			case <-time.After(3 * time.Second):
				t.Fatal("topic did not receive the request")
			}
			if !test.deadline {
				cancel()
			}
			select {
			case err := <-completed:
				require.ErrorIs(t, err, wantErr)
			case <-time.After(3 * time.Second):
				t.Fatal("publisher kept waiting for a topic reply")
			}
		})
	}
}

func TestPubSubPublisherRetainsRetryOptions(t *testing.T) {
	const topic = "orders"
	for _, cancelRetry := range []bool{false, true} {
		name := "retry after dead letter"
		if cancelRetry {
			name = "caller cancels before retry"
		}
		t.Run(name, func(t *testing.T) {
			node := newClusterForTest(t.Name(), nil)
			t.Cleanup(node.ActorSystem.Shutdown)
			pid := node.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				if _, ok := ctx.Message().(*PubSubBatch); ok {
					ctx.Respond(&PublishResponse{Status: PublishStatus_Ok})
				}
			}))
			t.Cleanup(func() { node.ActorSystem.Root.Stop(pid) })
			deadPID := actor.NewPID(node.ActorSystem.Address(), "missing-topic-actor")
			node.PidCache.Set(topic, TopicActorKind, deadPID)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			retries := 0
			reply, err := node.Publisher().Publish(ctx, topic, wrapperspb.String("item"),
				WithRetryCount(2), WithRetryAction(func(attempt int) int {
					retries++
					node.PidCache.Set(topic, TopicActorKind, pid)
					if cancelRetry {
						cancel()
					}
					return attempt + 1
				}))
			require.Equal(t, 1, retries)
			if cancelRetry {
				require.ErrorIs(t, err, context.Canceled)
				require.Nil(t, reply)
			} else {
				require.NoError(t, err)
				require.NotNil(t, reply)
				require.Equal(t, PublishStatus_Ok, reply.GetStatus())
			}
		})
	}
}

func TestPubSubProducerDisposeCancelsPublish(t *testing.T) {
	const topic = "orders"
	node := newClusterForTest(t.Name(), nil)
	t.Cleanup(node.ActorSystem.Shutdown)
	received := make(chan struct{}, 1)
	pid := node.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		switch ctx.Message().(type) {
		case *Initialize:
			ctx.Respond(&Acknowledge{})
		case *PubSubBatch:
			received <- struct{}{}
		}
	}))
	t.Cleanup(func() { node.ActorSystem.Root.Stop(pid) })
	node.PidCache.Set(topic, TopicActorKind, pid)

	producer := node.BatchingProducer(topic, WithBatchingProducerPublishTimeout(10*time.Second))
	disposed := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-disposed:
		default:
			producer.Dispose()
		}
	})
	receipt, err := producer.Produce(t.Context(), wrapperspb.String("item"))
	require.NoError(t, err)
	select {
	case <-received:
	case <-time.After(3 * time.Second):
		t.Fatal("topic did not receive the producer's batch")
	}
	go func() {
		producer.Dispose()
		close(disposed)
	}()
	select {
	case <-disposed:
		require.True(t, receipt.IsCancelled())
	case <-time.After(3 * time.Second):
		t.Fatal("producer disposal kept waiting for a topic reply")
	}
}
