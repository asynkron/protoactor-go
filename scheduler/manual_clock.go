package scheduler

import (
	"sync"
	"time"
)

// ManualClock is a Clock advanced explicitly by a test. It owns all of its state;
// use a separate instance per test. The zero value starts at the zero time.
// Timers never run until Advance is called, even for non-positive delays.
type ManualClock struct {
	advanceMu sync.Mutex
	mu        sync.Mutex
	now       time.Time
	sequence  uint64
	timers    map[*manualTimer]struct{}
}

type manualTimer struct {
	clock    *ManualClock
	deadline time.Time
	sequence uint64
	callback func()
}

// NewManualClock creates a test clock starting at start.
func NewManualClock(start time.Time) *ManualClock {
	return &ManualClock{now: start}
}

// Now returns the current time of this clock.
func (c *ManualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// AfterFunc registers callback without running it. Advance admits it when its
// deadline is reached. A non-positive delay is due at the current clock time.
func (c *ManualClock) AfterFunc(delay time.Duration, callback func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &manualTimer{clock: c, callback: callback}
	c.arm(timer, delay)
	return timer
}

// Advance moves forward by elapsed, running due callbacks synchronously in
// deadline order, breaking ties by registration or reset order. It also runs
// callbacks rearmed within this time window, so a repeating schedule can deliver
// several times in one advance. It returns after these callbacks finish.
//
// Callbacks run without the timer-state lock and may register, stop or reset
// timers, or cancel their schedule. Concurrent Advance calls are serialized;
// callbacks must not call Advance themselves or wait for another Advance call.
// Continuously rearming at a non-positive delay can prevent Advance returning.
// A negative elapsed duration panics.
func (c *ManualClock) Advance(elapsed time.Duration) {
	if elapsed < 0 {
		panic("scheduler: cannot advance clock backwards")
	}
	c.advanceMu.Lock()
	defer c.advanceMu.Unlock()
	c.mu.Lock()
	target := c.now.Add(elapsed)
	for {
		timer := c.next(target)
		if timer == nil {
			c.now = target
			c.mu.Unlock()
			return
		}
		c.now = timer.deadline
		delete(c.timers, timer)
		c.mu.Unlock()
		timer.callback()
		c.mu.Lock()
	}
}

// arm and next require c.mu.
func (c *ManualClock) arm(timer *manualTimer, delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	if c.timers == nil {
		c.timers = make(map[*manualTimer]struct{})
	}
	c.sequence++
	timer.sequence = c.sequence
	timer.deadline = c.now.Add(delay)
	c.timers[timer] = struct{}{}
}

func (c *ManualClock) next(target time.Time) *manualTimer {
	var next *manualTimer
	for timer := range c.timers {
		if timer.deadline.After(target) {
			continue
		}
		if next == nil || timer.deadline.Before(next.deadline) ||
			timer.deadline.Equal(next.deadline) && timer.sequence < next.sequence {
			next = timer
		}
	}
	return next
}

func (t *manualTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	_, active := t.clock.timers[t]
	delete(t.clock.timers, t)
	return active
}

func (t *manualTimer) Reset(delay time.Duration) bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	_, active := t.clock.timers[t]
	t.clock.arm(t, delay)
	return active
}
