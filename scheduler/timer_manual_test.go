package scheduler

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

func TestTimerSchedulerManualClock(t *testing.T) {
	const delay = time.Second
	const interval = 2 * time.Second
	for _, test := range timerTestCases(delay, interval) {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			for _, override := range []bool{false, true} {
				name := "supplied sender"
				if override {
					name = "WithContext override"
				}
				t.Run(name, func(t *testing.T) {
					clock := NewManualClock(time.Unix(0, 0))
					pid := actor.NewPID("test", "target")
					message := &struct{ value string }{"hello"}
					calls := 0
					sender := &deliveryContext{deliver: func(request bool, gotPID *actor.PID, gotMessage interface{}) {
						calls++
						if request != test.request || gotPID != pid || gotMessage != message {
							t.Error("delivery changed dispatch, PID or message identity")
						}
					}}
					var registrations []TimerRegistration
					hook := WithRegistrationHook(func(registration TimerRegistration) {
						registrations = append(registrations, registration)
					})
					s := NewTimerScheduler(sender, WithClock(clock), hook)
					if override {
						unused := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) {
							t.Error("used constructor sender after WithContext override")
						}}
						s = NewTimerScheduler(unused, WithContext(sender), WithClock(clock), hook)
					}
					cancel := test.schedule(s, pid, message)
					defer cancel()
					wantRegistration := TimerRegistration{Operation: test.operation, Delay: delay}
					if test.repeated {
						wantRegistration.Interval = interval
					}
					// Registration is visible before any clock advancement.
					if len(registrations) != 1 || registrations[0] != wantRegistration {
						t.Fatalf("registrations = %v, want [%v]", registrations, wantRegistration)
					}
					if calls != 0 {
						t.Fatal("delivered without clock advancement")
					}
					clock.Advance(delay - time.Nanosecond)
					if calls != 0 {
						t.Fatal("delivered before initial deadline")
					}
					clock.Advance(time.Nanosecond)
					if calls != 1 {
						t.Fatalf("initial deliveries = %d, want 1", calls)
					}
					clock.Advance(interval - time.Nanosecond)
					if calls != 1 {
						t.Fatal("delivered before repeat deadline")
					}
					clock.Advance(time.Nanosecond)
					want := 1
					if test.repeated {
						want = 2
					}
					if calls != want {
						t.Fatalf("deliveries at repeat deadline = %d, want %d", calls, want)
					}
					clock.Advance(3 * interval)
					if test.repeated {
						want += 3
					}
					if calls != want || len(registrations) != 1 {
						t.Fatalf("after repeats: deliveries = %d, registrations = %v", calls, registrations)
					}
					cancel()
					cancel()
					clock.Advance(10 * interval)
					if calls != want {
						t.Fatal("delivered after cancellation between repeats")
					}
				})
			}
			t.Run("cancel before first tick", func(t *testing.T) {
				clock := NewManualClock(time.Time{})
				sender := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) {
					t.Error("cancelled schedule delivered")
				}}
				cancel := test.schedule(NewTimerScheduler(sender, WithClock(clock)), actor.NewPID("test", "target"), "hello")
				cancel()
				cancel()
				clock.Advance(delay + 10*interval)
			})
		})
	}
}

func TestRegistrationHookAfterArming(t *testing.T) {
	for _, test := range timerTestCases(time.Second, time.Hour) {
		t.Run(test.name, func(t *testing.T) {
			clock := NewManualClock(time.Time{})
			calls, registrations := 0, 0
			sender := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) { calls++ }}
			s := NewTimerScheduler(sender, WithClock(clock), WithRegistrationHook(func(registration TimerRegistration) {
				registrations++
				// The timer is already armed and the hook holds no scheduler lock.
				clock.Advance(registration.Delay)
				if calls != 1 {
					t.Fatal("hook ran before timer was armed")
				}
			}))
			cancel := test.schedule(s, actor.NewPID("test", "target"), "hello")
			cancel()
			clock.Advance(3 * time.Hour)
			if calls != 1 || registrations != 1 {
				t.Fatalf("deliveries = %d, registrations = %d, want 1 each", calls, registrations)
			}
		})
	}
}

func TestManualSchedulerNonPositiveDurations(t *testing.T) {
	for _, delay := range []time.Duration{0, -time.Second} {
		t.Run(delay.String(), func(t *testing.T) {
			for _, test := range timerTestCases(delay, 0) {
				t.Run(test.name, func(t *testing.T) {
					clock := NewManualClock(time.Time{})
					calls := 0
					var cancel CancelFunc
					sender := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) {
						calls++
						cancel() // Stop a zero-interval repeat within its first delivery.
					}}
					var got TimerRegistration
					s := NewTimerScheduler(sender, WithClock(clock), WithRegistrationHook(func(registration TimerRegistration) {
						got = registration
					}))
					cancel = test.schedule(s, actor.NewPID("test", "target"), "hello")
					defer cancel()
					if want := (TimerRegistration{Operation: test.operation, Delay: delay}); got != want {
						t.Fatalf("registration = %v, want %v", got, want)
					}
					if calls != 0 {
						t.Fatal("non-positive delay delivered without Advance")
					}
					clock.Advance(0)
					clock.Advance(time.Hour)
					if calls != 1 {
						t.Fatalf("deliveries = %d, want 1", calls)
					}
				})
			}
		})
	}
}

func TestManualSchedulerActorSender(t *testing.T) {
	for _, test := range timerTestCases(time.Second, time.Hour) {
		t.Run(test.name, func(t *testing.T) {
			clock := NewManualClock(time.Time{})
			system := actor.NewActorSystem()
			type delivery struct {
				sender  *actor.PID
				message string
			}
			delivered := make(chan delivery, 1)
			target := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				if message, ok := ctx.Message().(string); ok {
					delivered <- delivery{ctx.Sender(), message}
				}
			}))
			registered := make(chan TimerRegistration, 1)
			scheduled := make(chan CancelFunc)
			source := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				if _, ok := ctx.Message().(string); !ok {
					return
				}
				s := NewTimerScheduler(system.Root, WithClock(clock), WithContext(ctx),
					WithRegistrationHook(func(registration TimerRegistration) { registered <- registration }))
				scheduled <- test.schedule(s, target, "hello")
			}))
			t.Cleanup(func() {
				for _, pid := range []*actor.PID{source, target} {
					if err := system.Root.StopFuture(pid).Wait(); err != nil {
						t.Error(err)
					}
				}
			})
			system.Root.Send(source, "schedule")
			cancel := <-scheduled
			defer cancel()
			registration := <-registered
			clock.Advance(registration.Delay)
			got := <-delivered
			var wantSender *actor.PID
			if test.request {
				wantSender = source
			}
			if got.sender != wantSender || got.message != "hello" {
				t.Fatalf("delivery = %+v, want sender %v and message hello", got, wantSender)
			}
		})
	}
}

func TestManualSchedulerCancellationDuringDelivery(t *testing.T) {
	for _, test := range timerTestCases(time.Second, time.Second) {
		t.Run(test.name, func(t *testing.T) {
			for _, fromCallback := range []bool{false, true} {
				name := "concurrent cancellation"
				if fromCallback {
					name = "callback cancellation"
				}
				t.Run(name, func(t *testing.T) {
					clock := NewManualClock(time.Time{})
					entered := make(chan struct{})
					release := make(chan struct{})
					advanced := make(chan struct{})
					var calls atomic.Int32
					var cancel CancelFunc
					sender := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) {
						if calls.Add(1) != 1 {
							t.Error("unexpected additional delivery")
							return
						}
						close(entered)
						<-release
						if fromCallback {
							cancel()
							cancel()
						}
					}}
					cancel = test.schedule(NewTimerScheduler(sender, WithClock(clock)), actor.NewPID("test", "target"), "hello")
					defer cancel()
					go func() {
						clock.Advance(10 * time.Second)
						close(advanced)
					}()
					<-entered
					if !fromCallback {
						// All cancel calls must return while the callback is blocked.
						var cancelled sync.WaitGroup
						for range 8 {
							cancelled.Go(func() {
								cancel()
								cancel()
							})
						}
						cancelled.Wait()
					}
					close(release)
					<-advanced
					clock.Advance(time.Hour)
					if calls.Load() != 1 || len(clock.timers) != 0 {
						t.Fatal("cancelled callback delivered again or left an armed timer")
					}
				})
			}
		})
	}
}

func TestManualSchedulerCancelRacesWithAdvance(t *testing.T) {
	for _, test := range timerTestCases(time.Second, time.Second) {
		t.Run(test.name, func(t *testing.T) {
			for range 32 {
				clock := NewManualClock(time.Time{})
				var calls atomic.Int32
				sender := &deliveryContext{deliver: func(bool, *actor.PID, interface{}) { calls.Add(1) }}
				cancel := test.schedule(NewTimerScheduler(sender, WithClock(clock)), actor.NewPID("test", "target"), "hello")
				start := make(chan struct{})
				var workers sync.WaitGroup
				workers.Go(func() {
					<-start
					clock.Advance(10 * time.Second)
				})
				for range 2 {
					workers.Go(func() {
						<-start
						cancel()
						cancel()
					})
				}
				close(start)
				workers.Wait()
				before := calls.Load()
				clock.Advance(time.Hour)
				if calls.Load() != before || len(clock.timers) != 0 {
					t.Fatal("cancelled schedule delivered again or left an armed timer")
				}
			}
		})
	}
}
