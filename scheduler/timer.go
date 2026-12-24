package scheduler

import (
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// CancelFunc cancels a schedule. It is safe to call concurrently or repeatedly,
// including from a delivery callback. It does not wait for an admitted callback
// to finish or retract messages already queued for an actor.
type CancelFunc func()

// Stopper represents a resource that can be stopped.
type Stopper interface {
	// Stop stops the resource.
	Stop()
}

type repeatingTimer struct {
	mu        sync.Mutex
	timer     Timer
	cancelled bool
}

func startTimer(clock Clock, delay, interval time.Duration, fn func()) *repeatingTimer {
	t := &repeatingTimer{}
	// Publish the timer before even an immediate callback can use it.
	t.mu.Lock()
	t.timer = clock.AfterFunc(delay, func() {
		t.mu.Lock()
		cancelled := t.cancelled
		t.mu.Unlock()
		if cancelled {
			return
		}

		// Delivery may cancel this schedule; never hold mu across user code.
		fn()
		t.mu.Lock()
		if !t.cancelled {
			t.timer.Reset(interval)
		}
		t.mu.Unlock()
	})
	t.mu.Unlock()
	return t
}

func (t *repeatingTimer) cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.cancelled {
		t.cancelled = true
		t.timer.Stop()
	}
}

// TimerScheduler uses timers to send messages in the future and at regular intervals.
type TimerScheduler struct {
	ctx              actor.SenderContext
	clock            Clock
	registrationHook func(TimerRegistration)
}

type timerOptionFunc func(*TimerScheduler)

// WithContext overrides the sender supplied to NewTimerScheduler with ctx.
func WithContext(ctx actor.SenderContext) timerOptionFunc {
	return func(s *TimerScheduler) {
		s.ctx = ctx
	}
}

// WithClock selects the clock used by this scheduler. A nil clock panics.
// Without this option, timers use the standard library's real clock.
func WithClock(clock Clock) timerOptionFunc {
	if clock == nil {
		panic("scheduler: nil clock")
	}
	return func(s *TimerScheduler) {
		s.clock = clock
	}
}

// WithRegistrationHook observes each public scheduling call once, after its
// timer is armed and before the call returns. Repeats do not invoke the hook
// again. The hook runs synchronously on the caller, outside scheduler locks;
// hooks shared by concurrent callers must synchronize their own state.
// A callback may begin before the hook runs if the clock reaches its deadline,
// especially with real time and a non-positive delay. A nil hook disables observation.
func WithRegistrationHook(hook func(TimerRegistration)) timerOptionFunc {
	return func(s *TimerScheduler) {
		s.registrationHook = hook
	}
}

// NewTimerScheduler creates a scheduler using real time and sender for delivery.
// Options may override the sender, clock and registration hook for this instance.
func NewTimerScheduler(sender actor.SenderContext, opts ...timerOptionFunc) *TimerScheduler {
	s := &TimerScheduler{ctx: sender, clock: realClock{}}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SendOnce waits for the duration to elapse and then calls actor.SenderContext.Send to forward the message to pid.
func (s *TimerScheduler) SendOnce(delay time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	t := s.clock.AfterFunc(delay, func() {
		s.ctx.Send(pid, message)
	})
	s.register(TimerRegistration{Operation: OperationSendOnce, Delay: delay})

	return func() { t.Stop() }
}

// SendRepeatedly waits for delay and then calls Send to forward the message to pid.
// Each subsequent delivery starts interval after the previous Send returns.
// Cancellation during a callback lets that delivery finish and prevents rearming.
func (s *TimerScheduler) SendRepeatedly(delay, interval time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	t := startTimer(s.clock, delay, interval, func() {
		s.ctx.Send(pid, message)
	})
	s.register(TimerRegistration{Operation: OperationSendRepeatedly, Delay: delay, Interval: interval})
	return t.cancel
}

// RequestOnce waits for the duration to elapse and then calls actor.SenderContext.Request to forward the message to
// pid.
func (s *TimerScheduler) RequestOnce(delay time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	t := s.clock.AfterFunc(delay, func() {
		s.ctx.Request(pid, message)
	})
	s.register(TimerRegistration{Operation: OperationRequestOnce, Delay: delay})

	return func() { t.Stop() }
}

// RequestRepeatedly waits for delay and then calls Request to forward the message to pid.
// Each subsequent delivery starts interval after the previous Request returns.
// Cancellation during a callback lets that delivery finish and prevents rearming.
func (s *TimerScheduler) RequestRepeatedly(delay, interval time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	t := startTimer(s.clock, delay, interval, func() {
		s.ctx.Request(pid, message)
	})
	s.register(TimerRegistration{Operation: OperationRequestRepeatedly, Delay: delay, Interval: interval})
	return t.cancel
}

func (s *TimerScheduler) register(registration TimerRegistration) {
	if s.registrationHook != nil {
		s.registrationHook(registration)
	}
}
