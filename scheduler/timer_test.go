package scheduler

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// deliveryContext observes the scheduler's SenderContext boundary without
// involving an actor mailbox or duplicating actor delivery behavior.
type deliveryContext struct {
	actor.SenderContext
	deliver func(request bool, pid *actor.PID, message interface{})
}

func (c *deliveryContext) Send(pid *actor.PID, message interface{}) {
	c.deliver(false, pid, message)
}

func (c *deliveryContext) Request(pid *actor.PID, message interface{}) {
	c.deliver(true, pid, message)
}

type timerTestCase struct {
	name      string
	operation TimerOperation
	request   bool
	repeated  bool
	schedule  func(*TimerScheduler, *actor.PID, interface{}) CancelFunc
}

func timerTestCases(delay, interval time.Duration) []timerTestCase {
	return []timerTestCase{
		{"send once", OperationSendOnce, false, false, func(s *TimerScheduler, pid *actor.PID, message interface{}) CancelFunc {
			return s.SendOnce(delay, pid, message)
		}},
		{"request once", OperationRequestOnce, true, false, func(s *TimerScheduler, pid *actor.PID, message interface{}) CancelFunc {
			return s.RequestOnce(delay, pid, message)
		}},
		{"send repeatedly", OperationSendRepeatedly, false, true, func(s *TimerScheduler, pid *actor.PID, message interface{}) CancelFunc {
			return s.SendRepeatedly(delay, interval, pid, message)
		}},
		{"request repeatedly", OperationRequestRepeatedly, true, true, func(s *TimerScheduler, pid *actor.PID, message interface{}) CancelFunc {
			return s.RequestRepeatedly(delay, interval, pid, message)
		}},
	}
}

func TestNewTimerScheduler(t *testing.T) {
	const delay = time.Second
	const interval = 2 * time.Second
	for _, test := range timerTestCases(delay, interval) {
		t.Run(test.name, func(t *testing.T) {
			for _, override := range []bool{false, true} {
				name := "supplied sender"
				if override {
					name = "WithContext override"
				}
				t.Run(name, func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						pid := actor.NewPID("test", "target")
						message := &struct{ value string }{"hello"}
						// Timer callbacks and the test goroutine share this counter.
						// Virtual time does not synchronize ordinary memory accesses.
						var calls atomic.Int32
						sender := &deliveryContext{deliver: func(request bool, gotPID *actor.PID, gotMessage interface{}) {
							calls.Add(1)
							if request != test.request || gotPID != pid || gotMessage != message {
								t.Error("delivery changed dispatch, PID or message identity")
							}
						}}
						s := NewTimerScheduler(sender)
						if override {
							unused := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) {
								t.Error("used constructor sender after WithContext override")
							}}
							s = NewTimerScheduler(unused, WithContext(sender))
						}
						cancel := test.schedule(s, pid, message)
						defer cancel()
						synctest.Wait()
						if got := int(calls.Load()); got != 0 {
							t.Fatal("delivered before initial delay")
						}
						// These are virtual timer deadlines, not wall-clock speed limits.
						time.Sleep(delay)
						synctest.Wait()
						if got := int(calls.Load()); got != 1 {
							t.Fatalf("initial deliveries = %d, want 1", got)
						}
						time.Sleep(interval)
						synctest.Wait()
						want := 1
						if test.repeated {
							want = 2
						}
						if got := int(calls.Load()); got != want {
							t.Fatalf("deliveries after interval = %d, want %d", got, want)
						}
						cancel()
						cancel()
						time.Sleep(interval)
						synctest.Wait()
						if got := int(calls.Load()); got != want {
							t.Fatal("delivered after cancellation")
						}
					})
				})
			}
			t.Run("cancel before firing", func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					sender := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) {
						t.Error("cancelled schedule delivered")
					}}
					cancel := test.schedule(NewTimerScheduler(sender), actor.NewPID("test", "target"), "hello")
					cancel()
					cancel()
					time.Sleep(delay + interval)
					synctest.Wait()
				})
			})
		})
	}
}

func TestRepeatingTimerCancellationDuringDelivery(t *testing.T) {
	for _, fromCallback := range []bool{false, true} {
		name := "concurrent cancellation"
		if fromCallback {
			name = "callback cancellation"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				entered := make(chan struct{})
				release := make(chan struct{})
				var schedule *repeatingTimer
				schedule = startTimer(realClock{}, 0, time.Hour, func() {
					close(entered)
					<-release
					if fromCallback {
						schedule.cancel()
						schedule.cancel()
					}
				})
				defer schedule.cancel()
				<-entered
				if !fromCallback {
					// Must return while delivery is blocked, without joining it.
					schedule.cancel()
					schedule.cancel()
				}
				close(release)
				synctest.Wait()
				// Observe the actual runtime timer resource after callback completion.
				// No delivery-count assertion can detect a cancelled but rearmed timer.
				if schedule.timer.Stop() {
					t.Fatal("cancelled callback left an armed interval timer")
				}
			})
		})
	}
}

func TestRepeatingTimerFixedDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = time.Second
		entered := make(chan time.Time, 2)
		release := make(chan struct{})
		schedule := startTimer(realClock{}, 0, interval, func() {
			entered <- time.Now()
			<-release
		})
		defer schedule.cancel()
		first := <-entered
		// Hold delivery for several virtual intervals. It must not overlap or
		// consume the next interval while the supplied sender is still running.
		time.Sleep(3 * interval)
		synctest.Wait()
		if len(entered) != 0 {
			t.Fatal("overlapping repeating delivery")
		}
		close(release)
		synctest.Wait()
		second := <-entered
		if second.Sub(first) != 4*interval {
			t.Fatalf("next delivery at %v, want callback completion plus interval", second.Sub(first))
		}
	})
}
