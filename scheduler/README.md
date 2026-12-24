# Controlling scheduler time in tests

`NewTimerScheduler(sender)` continues to use real time. Pass `WithClock` to
select a clock for one scheduler. Each test should create its own `ManualClock`;
there is no global clock override. `WithContext` still overrides the sender,
and requests retain the supplied context's sender identity.

```go
clock := scheduler.NewManualClock(time.Unix(0, 0))
registrations := make(chan scheduler.TimerRegistration, 1)
s := scheduler.NewTimerScheduler(system.Root,
    scheduler.WithClock(clock),
    scheduler.WithRegistrationHook(func(registration scheduler.TimerRegistration) {
        registrations <- registration
    }),
)
cancel := s.SendRepeatedly(time.Second, 2*time.Second, target, "tick")
defer cancel()

registration := <-registrations // Initial delay, interval and operation are visible.
clock.Advance(registration.Delay) // One Send to target.
clock.Advance(3 * registration.Interval) // Three further Sends.
cancel()
cancel() // Safe to call repeatedly.
clock.Advance(time.Hour) // No further deliveries.
```

`SendOnce`, `SendRepeatedly`, `RequestOnce` and `RequestRepeatedly` each invoke
the optional registration hook once, after arming the initial timer and before
returning the cancel function. Rearming a repeat does not invoke it again. The
hook runs synchronously on the scheduling caller, outside scheduler locks.
Hooks used by concurrent callers must synchronize their own state. With real
time, delivery can start before the hook, particularly for a non-positive delay.
The recorded durations retain the caller's original values; the operation
distinguishes one-shot timers from repeats with a zero interval.

Repeats use a fixed delay: the next interval starts when the context's `Send`
or `Request` returns, with no overlapping callbacks for that schedule.
Cancellation is safe concurrently, more than once, and from inside a delivery
callback. It returns without waiting for an admitted callback. Such a callback
can finish its delivery, but a cancelled repeat cannot rearm. Cancellation
cannot retract a message already enqueued for an actor.

`ManualClock.Advance` runs due callbacks synchronously in deadline order,
including repeats due within the advanced window. Equal deadlines follow
registration/reset order. Negative timer delays are due at the current time;
`Advance(0)` runs them. Advancing backwards panics. Concurrent advances are
serialized. Callbacks can register, stop or reset timers and cancel schedules,
but must not call `Advance` or wait for another advance. Continuously rearming
a non-positive interval can keep an advance from returning; use positive repeat
intervals or cancel from the callback.

Advancing waits for the scheduler's context calls, which normally enqueue actor
messages. Wait on a receiver acknowledgement channel when a test needs to
observe actor processing; no sleep is needed for ordering. The existing default
clock tests also retain the real `time.AfterFunc` path under `testing/synctest`.

The canonical native quality gate includes uncached scheduler race tests,
repository lint and the full root-module suite with service prerequisites.
