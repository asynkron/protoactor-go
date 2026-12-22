package scheduler

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
)

var system = actor.NewActorSystem()

func TestNewTimerScheduler(t *testing.T) {
	// Advance time only when the timer and the actor have finished processing
	// the current tick. OS scheduling delays must not change the message count.
	run := func(t *testing.T, name string, test func(*testing.T)) {
		t.Run(name, func(t *testing.T) { synctest.Test(t, test) })
	}

	newActor := func(t *testing.T, n int) (pid *actor.PID, ch chan struct{}) {
		ch = make(chan struct{}, n)
		props := actor.PropsFromFunc(func(c actor.Context) {
			switch c.Message().(type) {
			case string:
				select {
				case ch <- struct{}{}:
				default:
					t.Errorf("exceeeded expected count %d", n)
				}
			}
		})
		pid = system.Root.Spawn(props)
		t.Cleanup(func() { system.Root.Stop(pid) })
		return pid, ch
	}

	// check verifies the number of times ch receives a message matches exp
	// and executes once more to ensure no further messages are received
	check := func(t *testing.T, ch chan struct{}, cancel CancelFunc, exp int) {
		got := 0
		for i := 0; i < exp+1; i++ {
			select {
			case <-ch:
				got++
				if got == exp {
					cancel()
				}
			case <-time.After(3 * time.Millisecond):
				if got != exp {
					assert.Fail(t, "failed to receive message")
				}
			}
		}
		cancel()
		assert.Equal(t, exp, got)
	}

	t.Run("does", func(t *testing.T) {
		run(t, "send once", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 1)
			tok := s.SendOnce(1*time.Millisecond, pid, "hello")

			check(t, ch, tok, 1)
		})

		run(t, "send repeatedly", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 5)
			tok := s.SendRepeatedly(1*time.Millisecond, 1*time.Millisecond, pid, "hello")
			check(t, ch, tok, 5)
		})

		run(t, "request once", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 1)
			tok := s.RequestOnce(1*time.Millisecond, pid, "hello")

			check(t, ch, tok, 1)
		})

		run(t, "request repeatedly", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 5)
			tok := s.RequestRepeatedly(1*time.Millisecond, 1*time.Millisecond, pid, "hello")
			check(t, ch, tok, 5)
		})
	})

	t.Run("does not", func(t *testing.T) {
		run(t, "send once", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 1)
			cancel := s.SendOnce(1*time.Millisecond, pid, "hello")
			cancel()
			check(t, ch, cancel, 0)
		})

		run(t, "send repeatedly", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 5)
			cancel := s.SendRepeatedly(1*time.Millisecond, 1*time.Millisecond, pid, "hello")
			cancel()
			check(t, ch, cancel, 0)
		})

		run(t, "request once", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 1)
			cancel := s.RequestOnce(1*time.Millisecond, pid, "hello")
			cancel()
			check(t, ch, cancel, 0)
		})

		run(t, "request repeatedly", func(t *testing.T) {
			s := NewTimerScheduler(system.Root)
			pid, ch := newActor(t, 5)
			cancel := s.RequestRepeatedly(1*time.Millisecond, 1*time.Millisecond, pid, "hello")
			cancel()
			check(t, ch, cancel, 0)
		})
	})
}
