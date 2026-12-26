package actor

import (
	"testing"
	"time"
)

func TestExponentialBackoffStrategy_DelaysAndInactivity(t *testing.T) {
	for _, test := range []struct {
		name   string
		jitter int
		delays []time.Duration
	}{
		{name: "minimum jitter", jitter: 0, delays: []time.Duration{3 * time.Second, 6 * time.Second, 9 * time.Second}},
		{name: "maximum jitter", jitter: 499, delays: []time.Duration{3499 * time.Millisecond, 6499 * time.Millisecond, 9499 * time.Millisecond}},
	} {
		t.Run(test.name, func(t *testing.T) {
			const initialBackoff = 3 * time.Second // Exceeds the 32-bit nanosecond limit.
			const backoffWindow = 30 * time.Second
			strategy, clock := newBackoffTestStrategy(backoffWindow, initialBackoff, test.jitter)
			stats := NewRestartStatistics()
			supervisor := &backoffTestSupervisor{}
			actorSystem := NewActorSystem()
			t.Cleanup(actorSystem.Shutdown)
			child := NewPID("test", "child")

			for index, delay := range test.delays {
				failureCount := index + 1
				strategy.HandleFailure(actorSystem, supervisor, child, stats, "failure", nil)
				if got := stats.FailureCount(); got != failureCount {
					t.Fatalf("failure count = %d, want %d", got, failureCount)
				}
				assertBackoffRestart(t, clock, supervisor, child, delay, failureCount)
			}

			// Use the same clock for timer delivery and RestartStatistics inactivity.
			clock.advance(backoffWindow)
			strategy.HandleFailure(actorSystem, supervisor, child, stats, "failure after inactivity", nil)
			if got := stats.FailureCount(); got != 1 {
				t.Fatalf("failure count after inactivity = %d, want 1", got)
			}
			assertBackoffRestart(t, clock, supervisor, child, test.delays[0], 4)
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
	if len(supervisor.reasons) != 2 || supervisor.reasons[0] != "first failure" || supervisor.reasons[1] != "second failure" {
		t.Fatalf("pending restarts lost their reasons: %v", supervisor.reasons)
	}
}

func TestExponentialBackoffStrategy_DurationBounds(t *testing.T) {
	const maxDuration time.Duration = 1<<63 - 1
	const maxWholeMilliseconds = maxDuration / time.Millisecond * time.Millisecond
	tests := []struct {
		name           string
		initialBackoff time.Duration
		failureCount   int
		jitter         int
		want           time.Duration
	}{
		{name: "above int32 nanoseconds", initialBackoff: 3 * time.Second, failureCount: 1, want: 3 * time.Second},
		{name: "successive delay above int32 nanoseconds", initialBackoff: 3 * time.Second, failureCount: 2, jitter: 499, want: 6499 * time.Millisecond},
		{name: "maximum duration quantized", initialBackoff: maxDuration, failureCount: 1, want: maxWholeMilliseconds},
		{name: "multiplication below limit", initialBackoff: maxWholeMilliseconds / 2, failureCount: 2, want: maxWholeMilliseconds},
		{name: "multiplication overflow", initialBackoff: maxWholeMilliseconds/2 + time.Millisecond, failureCount: 2, want: maxDuration},
		{name: "multiplication and jitter overflow", initialBackoff: maxDuration, failureCount: 2, jitter: 499, want: maxDuration},
		{name: "jitter below limit", initialBackoff: maxWholeMilliseconds - 500*time.Millisecond, failureCount: 1, jitter: 499, want: maxWholeMilliseconds - time.Millisecond},
		{name: "jitter at largest whole millisecond", initialBackoff: maxWholeMilliseconds - 499*time.Millisecond, failureCount: 1, jitter: 499, want: maxWholeMilliseconds},
		{name: "jitter overflow", initialBackoff: maxDuration - 1, failureCount: 1, jitter: 499, want: maxDuration},
		{name: "zero initial delay without jitter", failureCount: 1},
		{name: "zero initial delay with jitter", failureCount: 1, jitter: 499, want: 499 * time.Millisecond},
		{name: "submillisecond delay", initialBackoff: time.Millisecond - time.Nanosecond, failureCount: 2, jitter: 499, want: 499 * time.Millisecond},
		{name: "quantize before multiplication", initialBackoff: 1999 * time.Microsecond, failureCount: 2, want: 2 * time.Millisecond},
		{name: "negative initial delay", initialBackoff: -time.Second, failureCount: 2, jitter: 499, want: 499 * time.Millisecond},
		{name: "minimum initial duration", initialBackoff: -1 << 63, failureCount: 2, jitter: 499, want: 499 * time.Millisecond},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			strategy, clock := newBackoffTestStrategy(UnlimitedRetryWindow, test.initialBackoff, test.jitter)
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
		{name: "at window boundary", window: 10 * time.Second, failureAges: []time.Duration{10 * time.Second}, wantFailures: 1},
		{name: "some history still active", window: 10 * time.Second, failureAges: []time.Duration{11 * time.Second, 9 * time.Second}, wantFailures: 3},
		{name: "zero window resets history", failureAges: []time.Duration{time.Hour, 0}, wantFailures: 1},
		{name: "unlimited window retains history", window: UnlimitedRetryWindow, failureAges: []time.Duration{time.Hour, 2 * time.Hour}, wantFailures: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			strategy, clock := newBackoffTestStrategy(test.window, time.Second, 0)
			stats := NewRestartStatistics()
			for _, age := range test.failureAges {
				stats.failAt(clock.now.Add(-age))
			}
			supervisor := &backoffTestSupervisor{}
			actorSystem := NewActorSystem()
			t.Cleanup(actorSystem.Shutdown)
			child := NewPID("test", "child")
			strategy.HandleFailure(actorSystem, supervisor, child, stats, "failure", nil)
			if got := stats.FailureCount(); got != test.wantFailures {
				t.Fatalf("failure count = %d, want %d", got, test.wantFailures)
			}
			assertBackoffRestart(t, clock, supervisor, child, time.Duration(test.wantFailures)*time.Second, 1)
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
	reasons  []interface{}
}

// RestartChildren records each child restart requested by the strategy.
func (supervisor *backoffTestSupervisor) RestartChildren(reason interface{}, children ...*PID) {
	supervisor.restarts = append(supervisor.restarts, children...)
	supervisor.reasons = append(supervisor.reasons, reason)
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
	clock.advance(time.Nanosecond)
	if len(supervisor.restarts) != restartCount {
		t.Fatalf("duplicate restarts = %d, want %d", len(supervisor.restarts), restartCount)
	}
}
