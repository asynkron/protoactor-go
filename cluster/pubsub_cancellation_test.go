package cluster

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPubSubPublisherStopsWaiting(t *testing.T) {
	const topic = "orders"
	for _, initialize := range []bool{false, true} {
		for _, deadline := range []bool{false, true} {
			name := "publish"
			if initialize {
				name = "initialize"
			}
			if deadline {
				name += "/deadline"
			} else {
				name += "/cancel"
			}
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					node := newClusterForTest(t.Name(), nil)
					node.Config.RequestTimeoutTime = 24 * time.Hour
					t.Cleanup(node.ActorSystem.Shutdown)
					received := make(chan *actor.PID, 2)
					pid := node.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
						switch ctx.Message().(type) {
						case *Initialize, *PubSubBatch:
							received <- ctx.Sender()
						}
					}))
					t.Cleanup(func() { require.NoError(t, node.ActorSystem.Root.StopFuture(pid).Wait()) })
					node.PidCache.Set(topic, TopicActorKind, pid)

					ctx, cancel := context.WithCancel(t.Context())
					wantErr := context.Canceled
					if deadline {
						cancel()
						ctx, cancel = context.WithTimeout(t.Context(), time.Hour)
						wantErr = context.DeadlineExceeded
					}
					defer cancel()
					completed := make(chan error, 1)
					go func() {
						var err error
						if initialize {
							_, err = node.Publisher().Initialize(ctx, topic, PublisherConfig{})
						} else {
							_, err = node.Publisher().Publish(ctx, topic, wrapperspb.String("item"))
						}
						completed <- err
					}()
					synctest.Wait()
					var sender *actor.PID
					select {
					case sender = <-received:
					default:
						t.Fatal("topic did not admit the request")
					}
					if deadline {
						time.Sleep(time.Hour) // Advance the caller's deadline in virtual time.
					} else {
						cancel()
					}
					synctest.Wait()
					select {
					case err := <-completed:
						require.ErrorIs(t, err, wantErr)
					default:
						t.Fatal("publisher kept waiting for a topic reply")
					}
					require.Empty(t, received, "cancellation must not start another request")
					// Cancellation only ends the caller's wait. A late reply still
					// completes the underlying future, without retrying publication.
					node.ActorSystem.Root.Send(sender, &Acknowledge{})
					synctest.Wait()
				})
			})
		}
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
			t.Cleanup(func() { require.NoError(t, node.ActorSystem.Root.StopFuture(pid).Wait()) })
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

func TestPubSubProducerDisposeCancelsAdmittedWork(t *testing.T) {
	const topic = "orders"
	for _, initialize := range []bool{false, true} {
		name := "publishing"
		if initialize {
			name = "initializing"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				node := newClusterForTest(t.Name(), nil)
				node.Config.RequestTimeoutTime = 24 * time.Hour
				t.Cleanup(node.ActorSystem.Shutdown)
				received := make(chan *actor.PID, 1)
				pid := node.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
					switch ctx.Message().(type) {
					case *Initialize:
						if initialize {
							received <- ctx.Sender()
						} else {
							ctx.Respond(&Acknowledge{})
						}
					case *PubSubBatch:
						received <- ctx.Sender()
					}
				}))
				t.Cleanup(func() { require.NoError(t, node.ActorSystem.Root.StopFuture(pid).Wait()) })
				node.PidCache.Set(topic, TopicActorKind, pid)
				producer := node.BatchingProducer(topic, WithBatchingProducerPublishTimeout(24*time.Hour))
				t.Cleanup(producer.Dispose)
				receipt, err := producer.Produce(t.Context(), wrapperspb.String("item"))
				require.NoError(t, err)
				synctest.Wait()
				var sender *actor.PID
				select {
				case sender = <-received:
				default:
					t.Fatal("topic did not admit the producer request")
				}
				pending, err := producer.Produce(t.Context(), wrapperspb.String("queued"))
				require.NoError(t, err)
				disposeProducer(t, producer)
				for _, info := range []*ProduceProcessInfo{receipt, pending} {
					requireReceipt(t, info)
					require.True(t, info.IsCancelled())
				}
				node.ActorSystem.Root.Send(sender, &Acknowledge{})
				synctest.Wait()
			})
		})
	}
}
