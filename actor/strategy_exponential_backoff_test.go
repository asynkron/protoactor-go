package actor

import (
	"testing"
	"time"
)

func TestExponentialBackoffStrategy_DelaysAndInactivity(t *testing.T) {
	for _, jitter := range []int{0, 499} {
		name := "minimum jitter"
		if jitter != 0 {
			name = "maximum jitter"
		}
		t.Run(name, func(t *testing.T) {
			const initialBackoff = 3 * time.Second // Exceeds the 32-bit nanosecond limit.
			const backoffWindow = 30 * time.Second
			strategy, clock := newBackoffTestStrategy(backoffWindow, initialBackoff, jitter)
			stats := NewRestartStatistics()
			supervisor := &backoffTestSupervisor{}
			actorSystem := NewActorSystem()
			t.Cleanup(actorSystem.Shutdown)
			child := NewPID("test", "child")

			for failureCount := 1; failureCount <= 3; failureCount++ {
				strategy.HandleFailure(actorSystem, supervisor, child, stats, "failure", nil)
				if got := stats.FailureCount(); got != failureCount {
					t.Fatalf("failure count = %d, want %d", got, failureCount)
				}
				delay := time.Duration(failureCount)*initialBackoff + time.Duration(jitter)*time.Millisecond
				assertBackoffRestart(t, clock, supervisor, child, delay, failureCount)
			}

			// Use the same clock for timer delivery and RestartStatistics inactivity.
			clock.advance(backoffWindow)
			strategy.HandleFailure(actorSystem, supervisor, child, stats, "failure after inactivity", nil)
			if got := stats.FailureCount(); got != 1 {
				t.Fatalf("failure count after inactivity = %d, want 1", got)
			}
			assertBackoffRestart(t, clock, supervisor, child, initialBackoff+time.Duration(jitter)*time.Millisecond, 4)
			clock.advance(time.Hour)
			if len(supervisor.restarts) != 4 {
				t.Fatalf("scheduled failures restarted %d times, want 4", len(supervisor.restarts))
			}
		})
	}
}

func TestExponentialBackoffStrategy_PendingFailures(t *testing.T) {
	strategy, clock := newBackoffTestStrategy(time.Minute, time.Second, 0)
	stats := NewRestartStatistics()
	supervisor := &backoffTestSupervisor{}
	actorSystem := NewActorSystem()
	t.Cleanup(actorSystem.Shutdown)
	child := NewPID("test", "child")
	strategy.HandleFailure(actorSystem, supervisor, child, stats, "first failure", nil)
	strategy.HandleFailure(actorSystem, supervisor, child, stats, "second failure", nil)
	if len(clock.timers) != 2 {
		t.Fatalf("pending timers = %d, want 2", len(clock.timers))
	}
	for restartCount := 1; restartCount <= 2; restartCount++ {
		clock.advance(time.Second - time.Nanosecond)
		if len(supervisor.restarts) != restartCount-1 {
			t.Fatalf("early restarts = %d, want %d", len(supervisor.restarts), restartCount-1)
		}
		clock.advance(time.Nanosecond)
		if len(supervisor.restarts) != restartCount || supervisor.restarts[restartCount-1] != child {
			t.Fatalf("restarts = %v, want %d restarts of %v", supervisor.restarts, restartCount, child)
		}
	}
	clock.advance(time.Hour)
	if len(supervisor.restarts) != 2 {
		t.Fatalf("scheduled failures restarted %d times, want 2", len(supervisor.restarts))
	}
}

func TestExponentialBackoffStrategy_DurationBounds(t *testing.T) {
	const maxDuration time.Duration = 1<<63 - 1
	tests := []struct {
		name           string
		initialBackoff time.Duration
		failureCount   int
		jitter         int
		want           time.Duration
	}{
		{name: "above int32 nanoseconds", initialBackoff: 3 * time.Second, failureCount: 1, want: 3 * time.Second},
		{name: "successive delay above int32 nanoseconds", initialBackoff: 3 * time.Second, failureCount: 2, jitter: 499, want: 6499 * time.Millisecond},
		{name: "maximum duration", initialBackoff: maxDuration, failureCount: 1, want: maxDuration},
		{name: "multiplication below limit", initialBackoff: maxDuration / 2, failureCount: 2, want: maxDuration - 1},
		{name: "multiplication overflow", initialBackoff: maxDuration/2 + 1, failureCount: 2, want: maxDuration},
		{name: "multiplication and jitter overflow", initialBackoff: maxDuration, failureCount: 2, jitter: 499, want: maxDuration},
		{name: "jitter below limit", initialBackoff: maxDuration - 499*time.Millisecond - 1, failureCount: 1, jitter: 499, want: maxDuration - 1},
		{name: "jitter exactly at limit", initialBackoff: maxDuration - 499*time.Millisecond, failureCount: 1, jitter: 499, want: maxDuration},
		{name: "jitter overflow", initialBackoff: maxDuration - 1, failureCount: 1, jitter: 499, want: maxDuration},
		{name: "zero initial delay without jitter", failureCount: 1},
		{name: "zero initial delay with jitter", failureCount: 1, jitter: 499, want: 499 * time.Millisecond},
		{name: "negative initial delay", initialBackoff: -time.Second, failureCount: 2, jitter: 499, want: 499 * time.Millisecond},
		{name: "minimum initial duration", initialBackoff: -1 << 63, failureCount: 2, jitter: 499, want: 499 * time.Millisecond},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			strategy, clock := newBackoffTestStrategy(0, test.initialBackoff, test.jitter)
			stats := NewRestartStatistics()
			for failureCount := 1; failureCount < test.failureCount; failureCount++ {
				stats.failAt(clock.now)
			}
			supervisor := &backoffTestSupervisor{}
			actorSystem := NewActorSystem()
			t.Cleanup(actorSystem.Shutdown)
			child := NewPID("test", "child")
			strategy.HandleFailure(actorSystem, supervisor, child, stats, "failure", nil)
			assertBackoffRestart(t, clock, supervisor, child, test.want, 1)
		})
	}
}

func TestExponentialBackoffStrategy_FailureCount(t *testing.T) {
	tests := []struct {
		name         string
		window       time.Duration
		failureAges  []time.Duration
		wantFailures int
	}{
		{name: "no history", window: 10 * time.Second, wantFailures: 1},
		{name: "outside window", window: 10 * time.Second, failureAges: []time.Duration{11 * time.Second}, wantFailures: 1},
		{name: "at window boundary", window: 10 * time.Second, failureAges: []time.Duration{10 * time.Second}, wantFailures: 1},
		{name: "inside window", window: 10 * time.Second, failureAges: []time.Duration{9 * time.Second}, wantFailures: 2},
		{name: "some history still active", window: 10 * time.Second, failureAges: []time.Duration{11 * time.Second, 9 * time.Second}, wantFailures: 3},
		{name: "zero window retains history", failureAges: []time.Duration{time.Hour, 2 * time.Hour}, wantFailures: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			strategy, clock := newBackoffTestStrategy(test.window, time.Second, 0)
			stats := NewRestartStatistics()
			for _, age := range test.failureAges {
				stats.failAt(clock.now.Add(-age))
			}
			strategy.setFailureCount(stats)
			if got := stats.FailureCount(); got != test.wantFailures {
				t.Fatalf("failure count = %d, want %d", got, test.wantFailures)
			}
		})
	}
}

type backoffTestTimer struct {
	due      time.Time
	callback func()
}

type backoffTestClock struct {
	now    time.Time
	timers []backoffTestTimer
}

func (clock *backoffTestClock) afterFunc(delay time.Duration, callback func()) *time.Timer {
	clock.timers = append(clock.timers, backoffTestTimer{due: clock.now.Add(delay), callback: callback})
	return nil
}

func (clock *backoffTestClock) advance(elapsed time.Duration) {
	clock.now = clock.now.Add(elapsed)
	pending := clock.timers
	clock.timers = nil
	for _, timer := range pending {
		if timer.due.After(clock.now) {
			clock.timers = append(clock.timers, timer)
		} else {
			timer.callback()
		}
	}
}

type backoffTestSupervisor struct {
	Supervisor
	restarts []*PID
}

// RestartChildren records each child restart requested by the strategy.
func (supervisor *backoffTestSupervisor) RestartChildren(children ...*PID) {
	supervisor.restarts = append(supervisor.restarts, children...)
}

func newBackoffTestStrategy(window, initialBackoff time.Duration, jitter int) (*exponentialBackoffStrategy, *backoffTestClock) {
	clock := &backoffTestClock{now: time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)}
	strategy := NewExponentialBackoffStrategy(window, initialBackoff).(*exponentialBackoffStrategy)
	strategy.now = func() time.Time { return clock.now }
	strategy.afterFunc = clock.afterFunc
	strategy.randomIntn = func(limit int) int {
		if jitter == 0 {
			return 0
		}
		return limit - 1
	}
	return strategy, clock
}

func assertBackoffRestart(t *testing.T, clock *backoffTestClock, supervisor *backoffTestSupervisor, child *PID, delay time.Duration, restartCount int) {
	t.Helper()
	if len(clock.timers) != 1 {
		t.Fatalf("pending timers = %d, want 1", len(clock.timers))
	}
	if got := clock.timers[0].due.Sub(clock.now); got != delay {
		t.Fatalf("scheduled delay = %v, want %v", got, delay)
	}
	if len(supervisor.restarts) != restartCount-1 {
		t.Fatalf("restarts before timer delivery = %d, want %d", len(supervisor.restarts), restartCount-1)
	}
	if delay > 0 {
		clock.advance(delay - time.Nanosecond)
		if len(supervisor.restarts) != restartCount-1 {
			t.Fatalf("early restarts = %d, want %d", len(supervisor.restarts), restartCount-1)
		}
		clock.advance(time.Nanosecond)
	} else {
		clock.advance(0)
	}
	if len(supervisor.restarts) != restartCount || supervisor.restarts[restartCount-1] != child {
		t.Fatalf("restarts = %v, want %d restarts of %v", supervisor.restarts, restartCount, child)
	}
	if len(clock.timers) != 0 {
		t.Fatalf("pending timers after restart = %d, want 0", len(clock.timers))
	}
}
