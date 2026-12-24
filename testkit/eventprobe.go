package testkit

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/eventstream"
)

// ErrEventProbeClosed indicates that an event probe was closed before a match.
var ErrEventProbeClosed = errors.New("event probe closed")

// EventProbe observes the first local event of type T satisfying its predicate.
// Create one with NewEventProbe or NewEventProbeWhere before the action under
// test, then call Wait. Only the match and the last unmatched event are retained.
// A probe must not be copied after creation.
type EventProbe[T any] struct {
	stream       *eventstream.EventStream
	subscription *eventstream.Subscription
	predicate    func(T) bool
	expected     string
	closeOnce    sync.Once

	mu      sync.Mutex
	done    chan struct{}
	closed  bool
	matched bool
	event   T
	last    interface{}
	seen    bool
}

// NewEventProbe subscribes immediately to events assignable to T, using Go type
// assertion semantics. Call it before triggering the action under test.
// Wait removes the subscription; t.Cleanup also removes it if Wait is never
// called. The test argument may be a *testing.T or another cleanup registrar.
func NewEventProbe[T any](t interface{ Cleanup(func()) }, stream *eventstream.EventStream) *EventProbe[T] {
	return NewEventProbeWhere[T](t, stream, "", nil)
}

// NewEventProbeWhere subscribes immediately to events assignable to T that
// satisfy predicate. The description explains the expected condition in failures.
// A nil predicate matches any event assignable to T.
//
// The predicate runs synchronously on the publishing goroutine, outside the
// probe's lock. It must return promptly and be safe for concurrent calls, just
// like an event stream predicate. A predicate already running may finish after
// Close, but its result will be ignored. Wait and t.Cleanup both unsubscribe.
func NewEventProbeWhere[T any](t interface{ Cleanup(func()) }, stream *eventstream.EventStream, description string, predicate func(T) bool) *EventProbe[T] {
	expected := fmt.Sprintf("of type %v", reflect.TypeFor[T]())
	if predicate != nil {
		if description == "" {
			description = "the predicate"
		}
		expected += " matching " + description
	}
	probe := &EventProbe[T]{
		stream:    stream,
		predicate: predicate,
		expected:  expected,
		done:      make(chan struct{}),
	}
	probe.subscription = stream.Subscribe(probe.observe)
	t.Cleanup(probe.Close)
	return probe
}

func (p *EventProbe[T]) observe(event interface{}) {
	p.mu.Lock()
	finished := p.closed || p.matched
	p.mu.Unlock()
	if finished {
		return
	}

	typed, matches := event.(T)
	if matches && p.predicate != nil {
		matches = p.predicate(typed)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.matched {
		return
	}
	if matches {
		p.event = typed
		p.matched = true
		// Signal completion without sending on a channel or waiting for Wait.
		close(p.done)
		return
	}
	p.last = event
	p.seen = true
}

// Wait returns the first matching event or an error describing the expectation
// and the last unmatched event (or that no events arrived). It always removes
// the subscription before returning. A nonpositive timeout defaults to one
// second; ctx must be non-nil. The timeout starts when Wait is called.
//
// Cancellation errors wrap ctx.Err(), timeouts wrap context.DeadlineExceeded,
// and early Close or test cleanup wraps ErrEventProbeClosed. A match recorded
// before the probe closes takes precedence over cancellation or timeout. Later
// Wait calls can retrieve that same match; a closed probe cannot record new events.
func (p *EventProbe[T]) Wait(ctx context.Context, timeout time.Duration) (T, error) {
	if timeout <= 0 {
		timeout = time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var cause error
	select {
	case <-p.done:
		cause = ErrEventProbeClosed
	case <-ctx.Done():
		cause = ctx.Err()
	case <-timer.C:
		cause = context.DeadlineExceeded
	}
	p.Close()

	p.mu.Lock()
	matched, event, last, seen := p.matched, p.event, p.last, p.seen
	p.mu.Unlock()
	if matched {
		return event, nil
	}

	var zero T
	if !seen {
		return zero, fmt.Errorf("expected event %s within %v: %w; no events received", p.expected, timeout, cause)
	}
	return zero, fmt.Errorf("expected event %s within %v: %w; last unmatched event: %T(%#v)", p.expected, timeout, cause, last, last)
}

// Close removes the subscription and unblocks Wait. It is safe to repeat and to
// call concurrently with publishing, waiting, cancellation, or test cleanup.
// It does not wait for predicates or callbacks already captured by Publish.
func (p *EventProbe[T]) Close() {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		if !p.matched {
			close(p.done)
		}
		p.mu.Unlock()
		p.stream.Unsubscribe(p.subscription)
	})
}
