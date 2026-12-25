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

func TestAwaitConditionCancellationDuringMatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := AwaitCondition(ctx, func() bool {
		cancel()
		return true
	}, time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation during evaluation must take precedence over success: %v", err)
	}
}

func TestAwaitConditionDeadlineDuringMatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := AwaitCondition(ctx, func() bool {
		<-ctx.Done()
		return true
	}, time.Second)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline during evaluation must take precedence over success: %v", err)
	}
}
