package actor_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/ctxext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Embedding the existing interface models decorators compiled without any
// lifetime-specific methods. The same decorator survives every restart.
type lifetimeDecorator struct{ actor.Context }

type lifetimeObservation struct {
	context context.Context
	exited  <-chan struct{}
}

type lifetimeEvent struct {
	name    string
	context context.Context
	err     error
}

type lifetimeFinalizer struct {
	id       ctxext.ContextExtensionID
	finalize func()
}

// ExtensionID identifies this test's actor-local cleanup hook.
func (e *lifetimeFinalizer) ExtensionID() ctxext.ContextExtensionID { return e.id }

// Finalize observes the lifetime after the final lifecycle delivery.
func (e *lifetimeFinalizer) Finalize() { e.finalize() }

type lifetimeCheck struct{}

type lifetimeFixture struct {
	*reentryFixture
	lifetimes chan lifetimeObservation
	events    chan lifetimeEvent
	checks    chan error
	workers   sync.WaitGroup
	abort     chan struct{}
}

func newLifetimeFixture(t *testing.T) *lifetimeFixture {
	t.Helper()
	f := &lifetimeFixture{
		lifetimes: make(chan lifetimeObservation, 1),
		events:    make(chan lifetimeEvent, 64),
		checks:    make(chan error, 2),
		abort:     make(chan struct{}),
	}
	// This cleanup runs after the reentry fixture has joined actor termination.
	// Abort also releases workers if a broken cancellation assertion ends a test.
	t.Cleanup(func() {
		close(f.abort)
		f.workers.Wait()
	})
	record := func(name string, ctx actor.ExtensionContext) {
		lifetime := actor.LifetimeContext(ctx)
		f.events <- lifetimeEvent{name: name, context: lifetime, err: lifetime.Err()}
	}
	finalizerID := ctxext.NextContextExtensionID()
	f.reentryFixture = newReentryFixture(t,
		actor.WithOnInit(func(ctx actor.Context) {
			ctx.Set(&lifetimeFinalizer{id: finalizerID, finalize: func() { record("finalized", ctx) }})
		}),
		actor.WithContextDecorator(func(next actor.ContextDecoratorFunc) actor.ContextDecoratorFunc {
			return func(ctx actor.Context) actor.Context { return &lifetimeDecorator{Context: next(ctx)} }
		}),
		actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
			return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
				switch envelope.Message.(type) {
				case *actor.Started:
					lifetime := actor.LifetimeContext(ctx)
					exited := make(chan struct{})
					f.workers.Add(1)
					go func() {
						defer f.workers.Done()
						defer close(exited)
						select {
						case <-lifetime.Done():
						case <-f.abort:
						}
					}()
					f.lifetimes <- lifetimeObservation{context: lifetime, exited: exited}
				case *actor.Restarting:
					record("restarting", ctx)
				case *actor.Stopping:
					record("stopping", ctx)
				case *actor.Stopped:
					record("stopped", ctx)
				case lifetimeCheck:
					f.checks <- actor.LifetimeContext(ctx).Err()
				}
				next(ctx, envelope)
			}
		}),
	)
	return f
}

func assertLifetimeLive(t *testing.T, observation lifetimeObservation) {
	t.Helper()
	require.NoError(t, observation.context.Err())
	_, hasDeadline := observation.context.Deadline()
	assert.False(t, hasDeadline)
	select {
	case <-observation.context.Done():
		t.Fatal("live actor lifetime is canceled")
	default:
	}
}

func assertLifetimeExited(t *testing.T, observation lifetimeObservation) {
	t.Helper()
	awaitReentry(t, observation.exited)
	require.ErrorIs(t, observation.context.Err(), context.Canceled)
}

func (f *lifetimeFixture) expectEvent(t *testing.T, name string, lifetime context.Context) {
	t.Helper()
	event := awaitReentry(t, f.events)
	assert.Equal(t, name, event.name)
	assert.Same(t, lifetime, event.context)
	assert.ErrorIs(t, event.err, context.Canceled, "lifetime must be canceled before lifecycle delivery")
}

// TestLifetimeContextStopAndPoison checks mailbox-time cancellation and preserves
// the system Stop priority and Poison's position behind queued user messages.
func TestLifetimeContextStopAndPoison(t *testing.T) {
	for _, operation := range []string{"stop", "poison"} {
		t.Run(operation, func(t *testing.T) {
			f := newLifetimeFixture(t)
			lifetime := awaitReentry(t, f.lifetimes)
			assertLifetimeLive(t, lifetime)
			turn := newReentryGate(t)
			f.system.Root.Send(f.pid, turn)
			awaitReentry(t, turn.entered)
			f.system.Root.Send(f.pid, lifetimeCheck{})
			var stopped actor.Future
			if operation == "stop" {
				stopped = f.system.Root.StopFuture(f.pid)
			} else {
				stopped = f.system.Root.PoisonFuture(f.pid)
			}
			assertLifetimeLive(t, lifetime)
			turn.unblock()
			require.NoError(t, stopped.Wait())
			assertLifetimeExited(t, lifetime)
			f.barrier(t)
			if operation == "poison" {
				require.NoError(t, awaitReentry(t, f.checks), "queued work must see a live lifetime before Poison")
			}
			assert.Empty(t, f.checks, "Stop must discard queued actor work")
			f.expectEvent(t, "stopping", lifetime.context)
			f.expectEvent(t, "stopped", lifetime.context)
			f.expectEvent(t, "finalized", lifetime.context)
		})
	}
}

// TestLifetimeContextPhase1Restart repeats the full phase-exit scenario on one
// PID. Every old worker is joined before the next iteration, without sleeps.
func TestLifetimeContextPhase1Restart(t *testing.T) {
	f := newLifetimeFixture(t)
	current := awaitReentry(t, f.lifetimes)
	assertLifetimeLive(t, current)
	originalPID := f.pid
	for instance := 2; instance <= 21; instance++ {
		pending := f.future(t, -1)
		f.request(t, pending, instance-1)
		f.delayReply(t, pending)
		f.barrier(t)

		f.process.SendSystemMessage(f.pid, &actor.Restart{})
		require.Equal(t, instance, awaitReentry(t, f.started))
		replacement := awaitReentry(t, f.lifetimes)
		assertLifetimeExited(t, current)
		assertLifetimeLive(t, replacement)
		require.NotSame(t, current.context, replacement.context)
		require.Same(t, originalPID, f.pid)
		f.expectEvent(t, "restarting", current.context)

		// Advance synchronously only after the replacement's Started. The future
		// enqueues the old callback before the barrier can observe the mailbox.
		f.clock.Advance(time.Second)
		f.barrier(t)
		assert.Empty(t, f.takeCallbacks(), "old callback ran against a replacement")
		f.freshRequest(t, instance)
		current = replacement
	}
	require.NoError(t, f.system.Root.StopFuture(f.pid).Wait())
	assertLifetimeExited(t, current)
	f.expectEvent(t, "stopping", current.context)
	f.expectEvent(t, "stopped", current.context)
	f.expectEvent(t, "finalized", current.context)
	assert.Empty(t, f.events, "extensions must finalize exactly once at final stop")
}

// TestLifetimeContextCancelsBeforeChildShutdown holds a child in Stopping to
// distinguish cancellation from final termination and replacement creation.
func TestLifetimeContextCancelsBeforeChildShutdown(t *testing.T) {
	for _, restart := range []bool{false, true} {
		name := "stop"
		if restart {
			name = "restart"
		}
		t.Run(name, func(t *testing.T) {
			f := newLifetimeFixture(t)
			current := awaitReentry(t, f.lifetimes)
			child := &reentryChild{stopping: newReentryGate(t)}
			f.system.Root.Send(f.pid, child)
			f.barrier(t)
			var stopped actor.Future
			if restart {
				f.process.SendSystemMessage(f.pid, &actor.Restart{})
			} else {
				stopped = f.system.Root.StopFuture(f.pid)
			}
			awaitReentry(t, child.stopping.entered)
			assertLifetimeExited(t, current)
			if restart {
				f.expectEvent(t, "restarting", current.context)
			} else {
				f.expectEvent(t, "stopping", current.context)
			}
			f.barrier(t)
			assert.Empty(t, f.lifetimes, "replacement started before child shutdown")
			assert.Empty(t, f.events, "Stopped or extension cleanup preceded child shutdown")
			child.stopping.unblock()
			if restart {
				require.Equal(t, 2, awaitReentry(t, f.started))
				current = awaitReentry(t, f.lifetimes)
				assertLifetimeLive(t, current)
				assert.Empty(t, f.events, "restart finalized actor extensions")
				stopped = f.system.Root.StopFuture(f.pid)
				f.expectEvent(t, "stopping", current.context)
			}
			require.NoError(t, stopped.Wait())
			assertLifetimeExited(t, current)
			f.expectEvent(t, "stopped", current.context)
			f.expectEvent(t, "finalized", current.context)
		})
	}
}

type customLifetimeContext struct{ actor.ExtensionContext }

// Get models a custom context that does not supply runtime extensions.
func (customLifetimeContext) Get(ctxext.ContextExtensionID) ctxext.ContextExtension { return nil }

// TestLifetimeContextWithoutRuntimeSupport documents the compatibility fallback.
func TestLifetimeContextWithoutRuntimeSupport(t *testing.T) {
	for _, ctx := range []actor.ExtensionContext{nil, customLifetimeContext{}} {
		lifetime := actor.LifetimeContext(ctx)
		assert.Equal(t, context.Background(), lifetime)
		assert.Nil(t, lifetime.Done())
		assert.NoError(t, lifetime.Err())
	}
}
