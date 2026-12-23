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
	Stop()
}

type repeatingTimer struct {
	mu        sync.Mutex
	timer     *time.Timer
	cancelled bool
}

func startTimer(delay, interval time.Duration, fn func()) *repeatingTimer {
	t := &repeatingTimer{}
	// Publish the timer before even an immediate callback can use it.
	t.mu.Lock()
	t.timer = time.AfterFunc(delay, func() {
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
	ctx actor.SenderContext
}

type timerOptionFunc func(*TimerScheduler)

// WithContext overrides the sender supplied to NewTimerScheduler with ctx.
func WithContext(ctx actor.SenderContext) timerOptionFunc {
	return func(s *TimerScheduler) {
		s.ctx = ctx
	}
}

// NewTimerScheduler creates a scheduler using sender for message delivery.
// Options may override the supplied sender.
func NewTimerScheduler(sender actor.SenderContext, opts ...timerOptionFunc) *TimerScheduler {
	s := &TimerScheduler{ctx: sender}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SendOnce waits for the duration to elapse and then calls actor.SenderContext.Send to forward the message to pid.
func (s *TimerScheduler) SendOnce(delay time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	t := time.AfterFunc(delay, func() {
		s.ctx.Send(pid, message)
	})

	return func() { t.Stop() }
}

// SendRepeatedly waits for initial and then calls Send to forward the message to pid.
// Each subsequent delivery starts interval after the previous Send returns.
func (s *TimerScheduler) SendRepeatedly(initial, interval time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	return startTimer(initial, interval, func() {
		s.ctx.Send(pid, message)
	}).cancel
}

// RequestOnce waits for the duration to elapse and then calls actor.SenderContext.Request to forward the message to
// pid.
func (s *TimerScheduler) RequestOnce(delay time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	t := time.AfterFunc(delay, func() {
		s.ctx.Request(pid, message)
	})

	return func() { t.Stop() }
}

// RequestRepeatedly waits for delay and then calls Request to forward the message to pid.
// Each subsequent delivery starts interval after the previous Request returns.
func (s *TimerScheduler) RequestRepeatedly(delay, interval time.Duration, pid *actor.PID, message interface{}) CancelFunc {
	return startTimer(delay, interval, func() {
		s.ctx.Request(pid, message)
	}).cancel
}
