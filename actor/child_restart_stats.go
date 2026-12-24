package actor

import (
	"time"
)

// RestartStatistics records an actor's failures and when they occurred.
type RestartStatistics struct {
	failureTimes []time.Time
}

// NewRestartStatistics creates empty failure statistics.
func NewRestartStatistics() *RestartStatistics {
	return &RestartStatistics{[]time.Time{}}
}

// FailureCount returns the total number of recorded failures since the last reset.
func (rs *RestartStatistics) FailureCount() int {
	return len(rs.failureTimes)
}

// Fail records a failure at the current time.
func (rs *RestartStatistics) Fail() {
	rs.failAt(time.Now())
}

func (rs *RestartStatistics) failAt(now time.Time) {
	rs.failureTimes = append(rs.failureTimes, now)
}

// Reset clears the actor's recorded failure history.
func (rs *RestartStatistics) Reset() {
	rs.failureTimes = []time.Time{}
}

// NumberOfFailures counts failures younger than withinDuration at the current time.
// A zero duration counts all recorded failures; the window's older boundary is excluded.
func (rs *RestartStatistics) NumberOfFailures(withinDuration time.Duration) int {
	return rs.numberOfFailuresAt(withinDuration, time.Now())
}

func (rs *RestartStatistics) numberOfFailuresAt(withinDuration time.Duration, now time.Time) int {
	if withinDuration == 0 {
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
