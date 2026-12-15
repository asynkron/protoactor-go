package actor

import (
	"log/slog"
	"sync/atomic"
	"time"
)

// ShouldThrottle reports the current throttling valve state.
type ShouldThrottle func() Valve

// Valve represents the state of a rate limiter.
type Valve int32

const (
	// Open allows events to proceed without throttling.
	Open Valve = iota
	// Closing signals the last allowed event in the current period.
	Closing
	// Closed indicates events are currently throttled.
	Closed
)

// NewThrottle creates a throttle that allows up to maxEventsInPeriod events per period.
// This has no guarantees that the throttle opens exactly after the period, since it is reset asynchronously.
// Throughput has been prioritized over exact re-opening.
// throttledCallBack will be called with the number of events that were throttled after the period.
func NewThrottle(maxEventsInPeriod int32, period time.Duration, throttledCallBack func(int32)) ShouldThrottle {
	if period <= 0 {
		return func() Valve { return Open }
	}

	currentEvents := int32(0)

	startTimer := func(duration time.Duration) {
		go func() {
			// create ticker to mimic sleep, we do not want to put the goroutine to sleep
			// as it will schedule it out of the P making a syscall, we just want it to
			// halt for the given period of time
			ticker := time.NewTicker(duration)
			defer ticker.Stop()
			<-ticker.C // wait for the ticker to tick once

			timesCalled := atomic.SwapInt32(&currentEvents, 0)
			if timesCalled > maxEventsInPeriod && throttledCallBack != nil {
				throttledCallBack(timesCalled - maxEventsInPeriod)
			}
		}()
	}

	return func() Valve {
		tries := atomic.AddInt32(&currentEvents, 1)
		if tries == 1 {
			startTimer(period)
		}

		if tries == maxEventsInPeriod {
			return Closing
		}
		if tries > maxEventsInPeriod {
			return Closed
		}
		return Open
	}
}

// NewThrottleWithLogger creates a throttle that passes logger to throttledCallBack when events are throttled.
func NewThrottleWithLogger(logger *slog.Logger, maxEventsInPeriod int32, period time.Duration, throttledCallBack func(*slog.Logger, int32)) ShouldThrottle {
	if period <= 0 {
		return func() Valve { return Open }
	}

	currentEvents := int32(0)

	startTimer := func(duration time.Duration) {
		go func() {
			// create ticker to mimic sleep, we do not want to put the goroutine to sleep
			// as it will schedule it out of the P making a syscall, we just want it to
			// halt for the given period of time
			ticker := time.NewTicker(duration)
			defer ticker.Stop()
			<-ticker.C // wait for the ticker to tick once

			timesCalled := atomic.SwapInt32(&currentEvents, 0)
			if timesCalled > maxEventsInPeriod && throttledCallBack != nil {
				throttledCallBack(logger, timesCalled-maxEventsInPeriod)
			}
		}()
	}

	return func() Valve {
		tries := atomic.AddInt32(&currentEvents, 1)
		if tries == 1 {
			startTimer(period)
		}

		if tries == maxEventsInPeriod {
			return Closing
		}
		if tries > maxEventsInPeriod {
			return Closed
		}
		return Open
	}
}
