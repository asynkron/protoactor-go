package actor

import (
	"math/rand"
	"time"
)

// NewExponentialBackoffStrategy creates a new Supervisor strategy that restarts a faulting child using an exponential
// back off algorithm:
//
//	delay =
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
func (strategy *exponentialBackoffStrategy) HandleFailure(actorSystem *ActorSystem, supervisor Supervisor, child *PID, rs *RestartStatistics, reason interface{}, _ interface{}) {
	strategy.setFailureCount(rs)

	backoff := rs.FailureCount() * int(strategy.initialBackoff.Nanoseconds())
	noise := strategy.randomIntn(500)
	dur := time.Duration(backoff + noise)
	strategy.afterFunc(dur, func() {
		logFailure(actorSystem, child, reason, RestartDirective)
		supervisor.RestartChildren(child)
	})
}

func (strategy *exponentialBackoffStrategy) setFailureCount(rs *RestartStatistics) {
	now := strategy.now()
	if rs.numberOfFailuresAt(strategy.backoffWindow, now) == 0 {
		rs.Reset()
	}

	rs.failAt(now)
}
