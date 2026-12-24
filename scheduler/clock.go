package scheduler

import "time"

// Timer is a callback timer with the Stop and Reset semantics of time.Timer.
// Both methods must be safe to call concurrently with the callback and each
// other. Neither method waits for an already admitted callback to finish.
type Timer interface {
	// Stop prevents a pending callback, reporting whether the timer was active.
	Stop() bool
	// Reset schedules the callback after delay, reporting whether it was active.
	Reset(delay time.Duration) bool
}

// Clock creates callback timers for a TimerScheduler. AfterFunc must return
// without waiting for the callback and must not invoke it inline. Non-positive
// delays make the callback immediately eligible. Implementations must support
// concurrent use and return a non-nil Timer.
type Clock interface {
	// AfterFunc schedules callback after delay.
	AfterFunc(delay time.Duration, callback func()) Timer
}

type realClock struct{}

func (realClock) AfterFunc(delay time.Duration, callback func()) Timer {
	return time.AfterFunc(delay, callback)
}

// TimerOperation identifies the scheduling method that registered a timer.
type TimerOperation string

const (
	// OperationSendOnce identifies a SendOnce registration.
	OperationSendOnce TimerOperation = "send_once"
	// OperationSendRepeatedly identifies a SendRepeatedly registration.
	OperationSendRepeatedly TimerOperation = "send_repeatedly"
	// OperationRequestOnce identifies a RequestOnce registration.
	OperationRequestOnce TimerOperation = "request_once"
	// OperationRequestRepeatedly identifies a RequestRepeatedly registration.
	OperationRequestRepeatedly TimerOperation = "request_repeatedly"
)

// TimerRegistration describes one schedule, preserving the requested durations.
// It is passed by value to the hook configured with WithRegistrationHook.
type TimerRegistration struct {
	// Operation identifies the scheduling method.
	Operation TimerOperation
	// Delay is the initial delay before the first delivery.
	Delay time.Duration
	// Interval is the delay after each completed repeating delivery, or zero for
	// a one-shot operation. Operation distinguishes a zero-interval repeat.
	Interval time.Duration
}
