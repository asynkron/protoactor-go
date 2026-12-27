package actor

import (
	"math/rand"
	"time"
)

// NewExponentialBackoffStrategy creates a strategy that restarts a failing child
// after failureCount*initialBackoff plus uniformly random jitter of 0-499 milliseconds,
// sampled in whole milliseconds. The failure count increases by one per failure
// and resets after backoffWindow of inactivity. A zero window resets the count on
// each failure; UnlimitedRetryWindow retains all history.
// initialBackoff is truncated to whole milliseconds; non-positive values are
// treated as zero. Multiplication and jitter addition
// saturate at the maximum time.Duration (1<<63 - 1 nanoseconds) on overflow.
func NewExponentialBackoffStrategy(backoffWindow time.Duration, initialBackoff time.Duration) SupervisorStrategy {
	return &exponentialBackoffStrategy{
		backoffWindow:  backoffWindow,
		initialBackoff: initialBackoff,
		now:            time.Now,
		afterFunc:      time.AfterFunc,
		randomIntn:     rand.Intn,
	}
}

type exponentialBackoffStrategy struct {
	backoffWindow  time.Duration
	initialBackoff time.Duration
	now            func() time.Time
	afterFunc      func(time.Duration, func()) *time.Timer
	randomIntn     func(int) int
}

var _ SupervisorStrategy = &exponentialBackoffStrategy{}

// HandleFailure schedules one child restart after updating its failure history.
func (strategy *exponentialBackoffStrategy) HandleFailure(actorSystem *ActorSystem, supervisor Supervisor, child *PID, stats *RestartStatistics, reason interface{}, _ interface{}) {
	strategy.setFailureCount(stats)

	const maxDelay time.Duration = 1<<63 - 1
	delay := strategy.initialBackoff
	if delay < 0 {
		delay = 0
	}
	delay = delay / time.Millisecond * time.Millisecond
	failureCount := time.Duration(stats.FailureCount())
	if delay > maxDelay/failureCount {
		delay = maxDelay
	} else {
		delay *= failureCount
	}
	jitter := time.Duration(strategy.randomIntn(500)) * time.Millisecond
	if delay > maxDelay-jitter {
		delay = maxDelay
	} else {
		delay += jitter
	}
	strategy.afterFunc(delay, func() {
		logFailure(actorSystem, child, reason, RestartDirective)
		supervisor.RestartChildren(reason, child)
	})
}

func (strategy *exponentialBackoffStrategy) setFailureCount(stats *RestartStatistics) {
	now := strategy.now()
	if stats.numberOfFailuresAt(strategy.backoffWindow, now) == 0 {
		stats.Reset()
	}

	stats.failAt(now)
}
