package testkit

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAwaitConditionImmediateSuccess(t *testing.T) {
	for _, timeout := range []time.Duration{time.Second, 0, -time.Second} {
		if err := AwaitCondition(context.Background(), func() bool { return true }, timeout); err != nil {
			t.Fatalf("timeout %v: %v", timeout, err)
		}
	}
}

func TestAwaitConditionStateChange(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	observed := make(chan struct{})
	var once sync.Once
	var ready atomic.Bool
	changed := make(chan struct{})
	go func() {
		defer close(changed)
		select {
		case <-observed:
			ready.Store(true)
		case <-ctx.Done():
		}
	}()
	err := AwaitCondition(ctx, func() bool {
		matched := ready.Load()
		if !matched {
			once.Do(func() { close(observed) })
		}
		return matched
	}, 5*time.Second)
	cancel()
	<-changed
	if err != nil {
		t.Fatalf("expected state change to satisfy condition: %v", err)
	}
}

func TestAwaitConditionTimeout(t *testing.T) {
	for _, messages := range [][]string{nil, {"waiting for readiness"}} {
		diagnostic := "condition was not met within"
		if len(messages) > 0 {
			diagnostic = messages[0]
		}
		err := AwaitConditionAsync(func() bool { return false }, 50*time.Millisecond, messages...)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), diagnostic) {
			t.Fatalf("expected timeout with diagnostic %q, got %v", diagnostic, err)
		}
	}
}

func TestAwaitConditionTerminalContext(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	for _, ctx := range []context.Context{canceled, expired} {
		for _, messages := range [][]string{nil, {"custom diagnostic"}} {
			err := AwaitCondition(ctx, func() bool {
				t.Fatal("terminal context must not evaluate condition")
				return true
			}, time.Second, messages...)
			if !errors.Is(err, ctx.Err()) {
				t.Fatalf("expected %v, got %v", ctx.Err(), err)
			}
			if len(messages) > 0 && !strings.Contains(err.Error(), messages[0]) {
				t.Fatalf("missing custom diagnostic: %v", err)
			}
		}
	}
}

func TestAwaitConditionCancellationWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	observed := make(chan struct{})
	var once sync.Once
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-observed:
			cancel()
		case <-ctx.Done():
		}
	}()
	err := AwaitCondition(ctx, func() bool {
		once.Do(func() { close(observed) })
		return false
	}, 5*time.Second, "waiting for readiness")
	cancel()
	<-stopped
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "waiting for readiness") {
		t.Fatalf("expected cancellation with diagnostic, got %v", err)
	}
}

// delayedPropagationContext exposes a controlled terminal cause while holding
// cancellation callbacks for derived contexts until the test releases them.
type delayedPropagationContext struct {
	context.Context
	cause   error
	release <-chan struct{}
}

// Err exposes the selected cause only after the backing context ends. This lets
// the test signal deadline expiry without a wall-clock timer.
func (ctx delayedPropagationContext) Err() error {
	if ctx.Context.Err() != nil {
		return ctx.cause
	}
	return nil
}

// Value hides the underlying context's internal cancellation registration so
// derived contexts use AfterFunc rather than bypassing the propagation gate.
func (ctx delayedPropagationContext) Value(any) any { return nil }

// AfterFunc registers a callback with the real parent and delays its execution.
func (ctx delayedPropagationContext) AfterFunc(callback func()) func() bool {
	return context.AfterFunc(ctx.Context, func() {
		<-ctx.release
		callback()
	})
}

func TestAwaitConditionTerminalDuringMatch(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			for _, messages := range [][]string{nil, {"waiting for readiness"}} {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				diagnostic := "condition wait canceled"
				if cause == context.DeadlineExceeded {
					diagnostic = "condition was not met within"
				}
				release := make(chan struct{})
				defer close(release)
				delayedCtx := delayedPropagationContext{Context: ctx, cause: cause, release: release}
				err := AwaitCondition(delayedCtx, func() bool {
					cancel()
					<-ctx.Done()
					return true
				}, time.Hour, messages...)
				if len(messages) > 0 {
					diagnostic = messages[0]
				}
				if !errors.Is(err, cause) || !strings.Contains(err.Error(), diagnostic) {
					t.Fatalf("terminal caller must override a match before child cancellation, want %v with %q, got %v", cause, diagnostic, err)
				}
			}
		})
	}
}
