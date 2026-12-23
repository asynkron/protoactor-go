package cluster

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// Run each scenario at the public admission/receipt boundary in both queue modes.
func testProducerQueues(t *testing.T, run func(*testing.T, int)) {
	t.Helper()
	for name, capacity := range map[string]int{"unbounded": 0, "bounded": 64} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { run(t, capacity) })
		})
	}
}

func gatePublisherInitialization(t *testing.T, publisher *mockPublisher, err error) func() {
	t.Helper()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	publisher.initialize = func(ctx context.Context) (*Acknowledge, error) {
		select {
		case <-gate:
			return &Acknowledge{}, err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return release
}

func testProducer(t *testing.T, capacity int, publisher *mockPublisher, opts ...BatchingProducerConfigOption) *BatchingProducer {
	t.Helper()
	// These scenarios own producer lifecycle, not logging rate policy. Avoid
	// leaving the default throttle's reset goroutine in the synctest bubble;
	// the producer's retry timer must remain the only timer under test.
	opts = append(opts, WithBatchingProducerMaxQueueSize(capacity),
		WithBatchingProducerLogThrottle(func() actor.Valve { return actor.Closed }))
	producer := NewBatchingProducer(publisher, "topic", opts...)
	t.Cleanup(producer.Dispose)
	return producer
}

func produceNumber(t *testing.T, producer *BatchingProducer, ctx context.Context, number int32) *ProduceProcessInfo {
	t.Helper()
	info, err := producer.Produce(ctx, &TestMessage{Number: number})
	require.NoError(t, err)
	return info
}

func requireReceipt(t *testing.T, info *ProduceProcessInfo) {
	t.Helper()
	select {
	case <-info.Finished:
	default:
		t.Fatal("message has no terminal receipt")
	}
}

func disposeProducer(t *testing.T, producer *BatchingProducer) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		producer.Dispose()
		close(done)
	}()
	// Observe blocked goroutines without advancing the retry timer.
	synctest.Wait()
	select {
	case <-done:
	default:
		t.Fatal("producer shutdown left blocked work")
	}
}

func TestProducerBatchesInOrder(t *testing.T) {
	testProducerQueues(t, func(t *testing.T, capacity int) {
		var numbers []int32
		var sizes []int
		publisher := newMockPublisher(func(_ context.Context, batch *PubSubBatch) (*PublishResponse, error) {
			sizes = append(sizes, len(batch.Envelopes))
			for _, message := range batch.Envelopes {
				numbers = append(numbers, message.(*TestMessage).Number)
			}
			return &PublishResponse{}, nil
		})
		// Make complete batches available independently of consumer scheduling.
		release := gatePublisherInitialization(t, publisher, nil)
		producer := testProducer(t, capacity, publisher, WithBatchingProducerBatchSize(5))
		var infos []*ProduceProcessInfo
		var expected []int32
		for number := int32(0); number < 23; number++ {
			infos = append(infos, produceNumber(t, producer, context.Background(), number))
			expected = append(expected, number)
		}
		release()
		synctest.Wait()
		for _, info := range infos {
			requireReceipt(t, info)
			require.NoError(t, info.Err)
			require.False(t, info.IsCancelled())
		}
		require.Equal(t, expected, numbers)
		require.Contains(t, sizes, 5)
		for _, size := range sizes {
			require.LessOrEqual(t, size, 5)
		}
	})
}

func TestProducerRejectsFullQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		publisher := newMockPublisher(nil)
		release := gatePublisherInitialization(t, publisher, nil)
		producer := testProducer(t, 2, publisher)
		first := produceNumber(t, producer, context.Background(), 1)
		second := produceNumber(t, producer, context.Background(), 2)
		rejected, err := producer.Produce(context.Background(), &TestMessage{Number: 3})
		require.ErrorIs(t, err, &ProducerQueueFullException{})
		requireReceipt(t, rejected)
		require.ErrorIs(t, rejected.Err, err)
		release()
		synctest.Wait()
		for _, info := range []*ProduceProcessInfo{first, second} {
			requireReceipt(t, info)
			require.NoError(t, info.Err)
		}
	})
}

func TestProducerWakesFromIdleAndRejectsAfterDisposal(t *testing.T) {
	testProducerQueues(t, func(t *testing.T, capacity int) {
		producer := testProducer(t, capacity, newMockPublisher(nil))
		synctest.Wait()
		info := produceNumber(t, producer, context.Background(), 1)
		synctest.Wait()
		requireReceipt(t, info)
		require.NoError(t, info.Err)
		disposeProducer(t, producer)
		for range 16 {
			rejected, err := producer.Produce(context.Background(), &TestMessage{})
			require.ErrorIs(t, err, &InvalidOperationException{})
			requireReceipt(t, rejected)
			require.ErrorIs(t, rejected.Err, err)
		}
	})
}

func TestProducerShutdownCancelsRetriesAndPendingMessages(t *testing.T) {
	for name, decision := range map[string]*PublishingErrorDecision{
		"immediate": RetryBatchImmediately, "delayed": RetryBatchAfter(time.Hour),
	} {
		t.Run(name, func(t *testing.T) {
			testProducerQueues(t, func(t *testing.T, capacity int) {
				retrying := make(chan struct{})
				entered := sync.OnceFunc(func() { close(retrying) })
				var publishingContext context.Context
				publisher := newMockPublisher(func(ctx context.Context, _ *PubSubBatch) (*PublishResponse, error) {
					publishingContext = ctx
					return nil, errors.New("publish failed")
				})
				// For immediate retries, pause the handler until shutdown is requested.
				// Delayed retries instead wait on the producer's actual retry timer.
				producer := testProducer(t, capacity, publisher,
					WithBatchingProducerOnPublishingError(func(int, error, *PubSubBatch) *PublishingErrorDecision {
						entered()
						if decision == RetryBatchImmediately {
							<-publishingContext.Done()
						}
						return decision
					}))
				active := produceNumber(t, producer, context.Background(), 1)
				<-retrying
				synctest.Wait()
				pending := produceNumber(t, producer, context.Background(), 2)
				disposeProducer(t, producer)
				for _, info := range []*ProduceProcessInfo{active, pending} {
					requireReceipt(t, info)
					require.True(t, info.IsCancelled())
					require.NoError(t, info.Err)
				}
			})
		})
	}
}

func TestProducerRetriesAndCompletes(t *testing.T) {
	testProducerQueues(t, func(t *testing.T, capacity int) {
		attempts := 0
		var delivered int32
		publisher := newMockPublisher(func(_ context.Context, batch *PubSubBatch) (*PublishResponse, error) {
			attempts++
			if attempts <= 3 {
				return nil, errors.New("try again")
			}
			delivered = batch.Envelopes[0].(*TestMessage).Number
			return &PublishResponse{}, nil
		})
		var retries []int
		producer := testProducer(t, capacity, publisher,
			WithBatchingProducerOnPublishingError(func(retry int, _ error, _ *PubSubBatch) *PublishingErrorDecision {
				retries = append(retries, retry)
				return RetryBatchImmediately
			}))
		info := produceNumber(t, producer, context.Background(), 42)
		synctest.Wait()
		requireReceipt(t, info)
		require.NoError(t, info.Err)
		require.Equal(t, int32(42), delivered)
		require.Equal(t, []int{1, 2, 3}, retries)
	})
}

func TestProducerFailureDecisions(t *testing.T) {
	for _, decision := range []struct {
		name  string
		value *PublishingErrorDecision
		stops bool
	}{{"stop", FailBatchAndStop, true}, {"continue", FailBatchAndContinue, false}} {
		t.Run(decision.name, func(t *testing.T) {
			testProducerQueues(t, func(t *testing.T, capacity int) {
				failure := errors.New("publish failed")
				publisher := newMockPublisher(func(_ context.Context, batch *PubSubBatch) (*PublishResponse, error) {
					if batch.Envelopes[0].(*TestMessage).Number == 1 {
						return nil, failure
					}
					return &PublishResponse{}, nil
				})
				release := gatePublisherInitialization(t, publisher, nil)
				producer := testProducer(t, capacity, publisher, WithBatchingProducerBatchSize(1),
					WithBatchingProducerOnPublishingError(func(int, error, *PubSubBatch) *PublishingErrorDecision { return decision.value }))
				first := produceNumber(t, producer, context.Background(), 1)
				second := produceNumber(t, producer, context.Background(), 2)
				release()
				synctest.Wait()
				requireReceipt(t, first)
				require.ErrorIs(t, first.Err, failure)
				requireReceipt(t, second)
				if decision.stops {
					require.ErrorIs(t, second.Err, failure)
					_, err := producer.Produce(context.Background(), &TestMessage{})
					require.ErrorIs(t, err, &InvalidOperationException{})
				} else {
					require.NoError(t, second.Err)
				}
			})
		})
	}
}

func TestProducerCancellationPreservesBatchOrder(t *testing.T) {
	for _, duringRetry := range []bool{false, true} {
		name := "queued"
		if duringRetry {
			name = "retry"
		}
		t.Run(name, func(t *testing.T) {
			testProducerQueues(t, func(t *testing.T, capacity int) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				var numbers []int32
				failed := false
				publisher := newMockPublisher(func(_ context.Context, batch *PubSubBatch) (*PublishResponse, error) {
					if duringRetry && !failed {
						failed = true
						cancel()
						return nil, errors.New("retry after cancellation")
					}
					for _, message := range batch.Envelopes {
						numbers = append(numbers, message.(*TestMessage).Number)
					}
					return &PublishResponse{}, nil
				})
				release := gatePublisherInitialization(t, publisher, nil)
				producer := testProducer(t, capacity, publisher, WithBatchingProducerBatchSize(6),
					WithBatchingProducerOnPublishingError(func(int, error, *PubSubBatch) *PublishingErrorDecision { return RetryBatchImmediately }))
				var infos []*ProduceProcessInfo
				for number := int32(1); number <= 6; number++ {
					messageCtx := context.Background()
					if number%2 == 0 {
						messageCtx = ctx
					}
					infos = append(infos, produceNumber(t, producer, messageCtx, number))
				}
				if !duringRetry {
					cancel()
				}
				release()
				synctest.Wait()
				for i, info := range infos {
					requireReceipt(t, info)
					require.NoError(t, info.Err)
					require.Equal(t, i%2 == 1, info.IsCancelled())
				}
				require.Equal(t, []int32{1, 3, 5}, numbers)
			})
		})
	}
}

func TestProducerFullyCancelledRetryAllowsNextBatch(t *testing.T) {
	testProducerQueues(t, func(t *testing.T, capacity int) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var delivered []int32
		publisher := newMockPublisher(func(_ context.Context, batch *PubSubBatch) (*PublishResponse, error) {
			if batch.Envelopes[0].(*TestMessage).Number == 1 {
				cancel()
				return nil, errors.New("cancel this batch")
			}
			for _, message := range batch.Envelopes {
				delivered = append(delivered, message.(*TestMessage).Number)
			}
			return &PublishResponse{}, nil
		})
		release := gatePublisherInitialization(t, publisher, nil)
		producer := testProducer(t, capacity, publisher, WithBatchingProducerBatchSize(1),
			WithBatchingProducerOnPublishingError(func(int, error, *PubSubBatch) *PublishingErrorDecision { return RetryBatchImmediately }))
		cancelled := produceNumber(t, producer, ctx, 1)
		next := produceNumber(t, producer, context.Background(), 2)
		release()
		synctest.Wait()
		requireReceipt(t, cancelled)
		require.True(t, cancelled.IsCancelled())
		requireReceipt(t, next)
		require.NoError(t, next.Err)
		require.Equal(t, []int32{2}, delivered)
	})
}

func TestProducerInitializationFailureSettlesPendingMessages(t *testing.T) {
	testProducerQueues(t, func(t *testing.T, capacity int) {
		failure := errors.New("initialize failed")
		published := false
		publisher := newMockPublisher(func(context.Context, *PubSubBatch) (*PublishResponse, error) {
			published = true
			return &PublishResponse{}, nil
		})
		release := gatePublisherInitialization(t, publisher, failure)
		producer := testProducer(t, capacity, publisher)
		info := produceNumber(t, producer, context.Background(), 1)
		release()
		synctest.Wait()
		requireReceipt(t, info)
		require.ErrorIs(t, info.Err, failure)
		require.False(t, published)
		_, err := producer.Produce(context.Background(), &TestMessage{})
		require.ErrorIs(t, err, &InvalidOperationException{})
		disposeProducer(t, producer)
	})
}

func TestProducerConcurrentShutdownSettlesAdmissions(t *testing.T) {
	testProducerQueues(t, func(t *testing.T, capacity int) {
		publisher := newMockPublisher(func(ctx context.Context, _ *PubSubBatch) (*PublishResponse, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		producer := testProducer(t, capacity, publisher, WithBatchingProducerBatchSize(1))
		active := produceNumber(t, producer, context.Background(), 1)
		synctest.Wait()
		type admission struct {
			info *ProduceProcessInfo
			err  error
		}
		results := make(chan admission, 32)
		for range 32 {
			go func() {
				info, err := producer.Produce(context.Background(), &TestMessage{})
				results <- admission{info, err}
			}()
		}
		disposeProducer(t, producer)
		requireReceipt(t, active)
		for range 32 {
			result := <-results
			if result.err != nil {
				require.ErrorIs(t, result.err, &InvalidOperationException{})
			}
			requireReceipt(t, result.info)
		}
	})
}

type mockPublisher struct {
	initialize func(context.Context) (*Acknowledge, error)
	publish    func(context.Context, *PubSubBatch) (*PublishResponse, error)
}

func newMockPublisher(publish func(context.Context, *PubSubBatch) (*PublishResponse, error)) *mockPublisher {
	return &mockPublisher{publish: publish}
}

func (*mockPublisher) Logger() *slog.Logger { return slog.Default() }

func (m *mockPublisher) Initialize(ctx context.Context, _ string, _ PublisherConfig) (*Acknowledge, error) {
	if m.initialize != nil {
		return m.initialize(ctx)
	}
	return &Acknowledge{}, nil
}

func (m *mockPublisher) PublishBatch(ctx context.Context, _ string, batch *PubSubBatch, _ ...GrainCallOption) (*PublishResponse, error) {
	if m.publish != nil {
		return m.publish(ctx, batch)
	}
	return &PublishResponse{}, nil
}

func (m *mockPublisher) Publish(ctx context.Context, topic string, message proto.Message, opts ...GrainCallOption) (*PublishResponse, error) {
	return m.PublishBatch(ctx, topic, &PubSubBatch{Envelopes: []proto.Message{message}}, opts...)
}
