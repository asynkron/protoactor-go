package testkit_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/asynkron/protoactor-go/testkit"
	"github.com/stretchr/testify/require"
)

type probeEvent struct {
	ID string
}

type probeCleanup struct {
	cleanup func()
}

func (c *probeCleanup) Cleanup(cleanup func()) { c.cleanup = cleanup }

func TestEventProbeMatchesTypeBeforeWait(t *testing.T) {
	stream := eventstream.NewEventStream()
	baseline := stream.Length()
	probe := testkit.NewEventProbe[*probeEvent](t, stream)
	require.Equal(t, baseline+1, stream.Length())

	// Synchronous publication finishes before there is a waiter, even for a
	// burst larger than a typical probe mailbox. No unmatched event is queued.
	want := &probeEvent{ID: "first"}
	published := make(chan struct{})
	go func() {
		defer close(published)
		for i := 0; i < 1000; i++ {
			stream.Publish(i)
		}
		stream.Publish(want)
		stream.Publish(&probeEvent{ID: "second"})
	}()
	awaitProbeSignal(t, published)

	got, err := probe.Wait(context.Background(), time.Second)
	require.NoError(t, err)
	require.Same(t, want, got)
	require.Equal(t, baseline, stream.Length())
	probe.Close()
	probe.Close()
	got, err = probe.Wait(context.Background(), 0)
	require.NoError(t, err)
	require.Same(t, want, got)
	require.Equal(t, baseline, stream.Length())
}

func TestEventProbeMatchesPredicate(t *testing.T) {
	stream := eventstream.NewEventStream()
	baseline := stream.Length()
	probe := testkit.NewEventProbeWhere[*probeEvent](t, stream, "ID ready", func(event *probeEvent) bool {
		return event.ID == "ready"
	})
	stream.Publish("unrelated type")
	stream.Publish(&probeEvent{ID: "waiting"})
	want := &probeEvent{ID: "ready"}
	stream.Publish(want)

	got, err := probe.Wait(context.Background(), time.Second)
	require.NoError(t, err)
	require.Same(t, want, got)
	require.Equal(t, baseline, stream.Length())
}

func TestEventProbeMatchesInterfaceAndTypedNil(t *testing.T) {
	t.Run("interface", func(t *testing.T) {
		stream := eventstream.NewEventStream()
		baseline := stream.Length()
		probe := testkit.NewEventProbe[error](t, stream)
		stream.Publish("unrelated")
		want := errors.New("event error")
		stream.Publish(want)
		got, err := probe.Wait(context.Background(), time.Second)
		require.NoError(t, err)
		require.Same(t, want, got)
		require.Equal(t, baseline, stream.Length())
	})
	t.Run("typed nil", func(t *testing.T) {
		stream := eventstream.NewEventStream()
		baseline := stream.Length()
		probe := testkit.NewEventProbe[*probeEvent](t, stream)
		stream.Publish((*probeEvent)(nil))
		got, err := probe.Wait(context.Background(), time.Second)
		require.NoError(t, err)
		require.Nil(t, got)
		require.Equal(t, baseline, stream.Length())
	})
}

func TestEventProbeFailureReports(t *testing.T) {
	for _, test := range []struct {
		name    string
		events  []interface{}
		cancel  bool
		cleanup bool
		cause   error
		detail  string
	}{
		{name: "timeout without events", cause: context.DeadlineExceeded, detail: "no events received"},
		{name: "timeout with last unmatched", events: []interface{}{"old", 99}, cause: context.DeadlineExceeded, detail: "last unmatched event: int(99)"},
		{name: "nil is an event", events: []interface{}{nil}, cause: context.DeadlineExceeded, detail: "last unmatched event: <nil>(<nil>)"},
		{name: "predicate rejected", events: []interface{}{&probeEvent{ID: "last"}}, cause: context.DeadlineExceeded, detail: `ID:"last"`},
		{name: "cancelled", events: []interface{}{"cancel event"}, cancel: true, cause: context.Canceled, detail: `string("cancel event")`},
		{name: "closed", cleanup: true, cause: testkit.ErrEventProbeClosed, detail: "no events received"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stream := eventstream.NewEventStream()
			baseline := stream.Length()
			scope := &probeCleanup{}
			probe := testkit.NewEventProbeWhere[*probeEvent](scope, stream, "ID ready", func(event *probeEvent) bool {
				return event.ID == "ready"
			})
			t.Cleanup(scope.cleanup)
			for _, event := range test.events {
				stream.Publish(event)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.cancel {
				cancel()
			}
			if test.cleanup {
				scope.cleanup()
				scope.cleanup()
			}

			got, err := probe.Wait(ctx, 10*time.Millisecond)
			require.Nil(t, got)
			require.ErrorIs(t, err, test.cause)
			require.ErrorContains(t, err, "expected event of type *testkit_test.probeEvent matching ID ready")
			require.ErrorContains(t, err, test.detail)
			require.Equal(t, baseline, stream.Length())
		})
	}
}

func TestEventProbeTestCleanupWithoutWait(t *testing.T) {
	stream := eventstream.NewEventStream()
	baseline := stream.Length()
	var probe *testkit.EventProbe[int]
	t.Run("test ends early", func(t *testing.T) {
		probe = testkit.NewEventProbe[int](t, stream)
		require.Equal(t, baseline+1, stream.Length())
		stream.Publish("last unmatched")
	})
	require.Equal(t, baseline, stream.Length())
	stream.Publish(42)
	_, err := probe.Wait(context.Background(), time.Second)
	require.ErrorIs(t, err, testkit.ErrEventProbeClosed)
	require.ErrorContains(t, err, `string("last unmatched")`)
	probe.Close()
	require.Equal(t, baseline, stream.Length())
}

func TestEventProbeContextDeadline(t *testing.T) {
	stream := eventstream.NewEventStream()
	baseline := stream.Length()
	probe := testkit.NewEventProbe[int](t, stream)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := probe.Wait(ctx, time.Hour)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, baseline, stream.Length())
}

func TestEventProbeRecordedMatchSurvivesCancellationAndCleanup(t *testing.T) {
	stream := eventstream.NewEventStream()
	baseline := stream.Length()
	scope := &probeCleanup{}
	probe := testkit.NewEventProbe[int](scope, stream)
	t.Cleanup(scope.cleanup)
	stream.Publish(42)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	scope.cleanup()
	got, err := probe.Wait(ctx, time.Second)
	require.NoError(t, err)
	require.Equal(t, 42, got)
	require.Equal(t, baseline, stream.Length())
}

func TestEventProbeCleanupWithCapturedPublish(t *testing.T) {
	for _, mode := range []string{"cancel", "cleanup"} {
		t.Run(mode, func(t *testing.T) {
			stream := eventstream.NewEventStream()
			entered, release := make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			t.Cleanup(unblock)
			blocker := stream.Subscribe(func(event interface{}) {
				if event == "captured" {
					close(entered)
					<-release
				}
			})
			t.Cleanup(func() { stream.Unsubscribe(blocker) })
			var received atomic.Int32
			other := stream.Subscribe(func(interface{}) { received.Add(1) })
			t.Cleanup(func() { stream.Unsubscribe(other) })
			baseline := stream.Length()
			var predicateCalls atomic.Int32
			scope := &probeCleanup{}
			probe := testkit.NewEventProbeWhere[string](scope, stream, "never", func(string) bool {
				predicateCalls.Add(1)
				return false
			})
			t.Cleanup(scope.cleanup)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			waited := make(chan error, 1)
			go func() {
				_, err := probe.Wait(ctx, time.Hour)
				waited <- err
			}()
			published := make(chan struct{})
			go func() {
				defer close(published)
				stream.Publish("captured")
			}()
			awaitProbeSignal(t, entered) // Publish has already captured the probe.
			wantCause := testkit.ErrEventProbeClosed
			if mode == "cancel" {
				wantCause = context.Canceled
				cancel()
			} else {
				scope.cleanup()
			}
			select {
			case err := <-waited:
				require.ErrorIs(t, err, wantCause)
			case <-time.After(5 * time.Second):
				t.Fatal("cleanup or cancellation waited for a captured publisher")
			}
			require.Equal(t, baseline, stream.Length())
			probe.Close()
			scope.cleanup()
			unblock()
			awaitProbeSignal(t, published)
			stream.Publish("after cleanup")
			require.Equal(t, int32(2), received.Load())
			require.Zero(t, predicateCalls.Load(), "captured callbacks must ignore a closed probe")
			require.Equal(t, baseline, stream.Length())
		})
	}
}

func TestEventProbeCloseDuringPredicate(t *testing.T) {
	stream := eventstream.NewEventStream()
	var received atomic.Int32
	other := stream.Subscribe(func(interface{}) { received.Add(1) })
	t.Cleanup(func() { stream.Unsubscribe(other) })
	baseline := stream.Length()
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	probe := testkit.NewEventProbeWhere[int](t, stream, "blocked match", func(int) bool {
		close(entered)
		<-release
		return true
	})
	published := make(chan struct{})
	go func() {
		defer close(published)
		stream.Publish(1)
	}()
	awaitProbeSignal(t, entered)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		probe.Close()
	}()
	awaitProbeSignal(t, closed)
	require.Equal(t, baseline, stream.Length())
	// Another publish can complete while the removed predicate is still running.
	stream.Publish(2)
	require.Equal(t, int32(2), received.Load())
	_, err := probe.Wait(context.Background(), time.Second)
	require.ErrorIs(t, err, testkit.ErrEventProbeClosed)
	unblock()
	awaitProbeSignal(t, published)
	require.Equal(t, baseline, stream.Length())
}

func TestEventProbeConcurrentPublishCancellationAndCleanup(t *testing.T) {
	stream := eventstream.NewEventStream()
	var received atomic.Int32
	other := stream.Subscribe(func(interface{}) { received.Add(1) })
	t.Cleanup(func() { stream.Unsubscribe(other) })
	const iterations, events = 25, 100
	for i := 0; i < iterations; i++ {
		baseline := stream.Length()
		scope := &probeCleanup{}
		probe := testkit.NewEventProbeWhere[int](scope, stream, "final event", func(event int) bool { return event == events-1 })
		t.Cleanup(scope.cleanup)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		start := make(chan struct{})
		type result struct {
			event int
			err   error
		}
		waited := make(chan result, 1)
		go func() {
			<-start
			event, err := probe.Wait(ctx, time.Hour)
			waited <- result{event: event, err: err}
		}()
		publish := func() {
			for event := 0; event < events; event++ {
				stream.Publish(event)
			}
		}
		var workers sync.WaitGroup
		for _, work := range []func(){
			publish, publish, cancel, scope.cleanup, scope.cleanup, probe.Close,
		} {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				work()
			}()
		}
		finished := make(chan struct{})
		go func() { workers.Wait(); close(finished) }()
		close(start)
		awaitProbeSignal(t, finished)
		select {
		case got := <-waited:
			if got.err == nil {
				require.Equal(t, events-1, got.event)
			} else {
				require.True(t, errors.Is(got.err, context.Canceled) || errors.Is(got.err, testkit.ErrEventProbeClosed), "%v", got.err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("event probe wait did not finish after concurrent cleanup")
		}
		require.Equal(t, baseline, stream.Length())
		stream.Publish("after cleanup")
		require.Equal(t, int32((i+1)*(2*events+1)), received.Load())
	}
}

func awaitProbeSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("event probe operation did not finish")
	}
}
