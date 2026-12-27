package actor

import (
	"time"
)

// UnlimitedRetryWindow counts all failures since the last reset, like .NET's
// nullable retry window with a null value. A zero duration is an empty window.
const UnlimitedRetryWindow time.Duration = -1

// RestartStatistics records an actor's failures and when they occurred.
type RestartStatistics struct {
	failureTimes []time.Time
	now          func() time.Time
}

// NewRestartStatistics creates empty failure statistics.
func NewRestartStatistics() *RestartStatistics {
	return &RestartStatistics{}
}

// FailureCount returns the total number of recorded failures since the last reset.
func (rs *RestartStatistics) FailureCount() int {
	return len(rs.failureTimes)
}

// Fail records a failure at the current time.
func (rs *RestartStatistics) Fail() {
	rs.failAt(rs.currentTime())
}

func (rs *RestartStatistics) currentTime() time.Time {
	if rs.now != nil {
		return rs.now()
	}
	return time.Now()
}

func (rs *RestartStatistics) failAt(now time.Time) {
	rs.failureTimes = append(rs.failureTimes, now)
}

// Reset clears the actor's recorded failure history.
func (rs *RestartStatistics) Reset() {
	rs.failureTimes = []time.Time{}
}

// NumberOfFailures counts failures younger than withinDuration at the current time.
// UnlimitedRetryWindow counts all history. Zero counts no failures at nonnegative
// ages; a positive window excludes its older boundary.
func (rs *RestartStatistics) NumberOfFailures(withinDuration time.Duration) int {
	return rs.numberOfFailuresAt(withinDuration, rs.currentTime())
}

func (rs *RestartStatistics) numberOfFailuresAt(withinDuration time.Duration, now time.Time) int {
	if withinDuration == UnlimitedRetryWindow {
		return len(rs.failureTimes)
	}

	failureCount := 0

	for _, failureTime := range rs.failureTimes {
		if now.Sub(failureTime) < withinDuration {
			failureCount++
		}
	}

	return failureCount
}

func shouldStopAfterFailure(maxRetries int, window time.Duration, stats *RestartStatistics) bool {
	if maxRetries == 0 {
		return true
	}
	stats.Fail()
	if stats.NumberOfFailures(window) > maxRetries {
		stats.Reset()
		return true
	}
	return false
}
