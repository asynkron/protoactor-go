# TestKit event probes

Create an event probe before the action under test so synchronous publication
cannot outrun the subscription. Use the actor system's local `EventStream`, or
an isolated `eventstream.NewEventStream()` for a unit test.

```go
probe := testkit.NewEventProbeWhere[*OrderAccepted](t, system.EventStream,
	"order ID 42", func(event *OrderAccepted) bool { return event.ID == 42 })

submitOrder(42)
event, err := probe.Wait(ctx, time.Second)
require.NoError(t, err)
require.Equal(t, 42, event.ID)
```

Use `NewEventProbe[*OrderAccepted](t, system.EventStream)` to match by type
alone. Type matching uses Go type assertions, so interface types and typed nil
pointers are supported. An untyped nil event has no dynamic type and is unmatched.

`Wait` starts a bounded wait and removes the subscription on every return path.
A nonpositive timeout defaults to one second. Context cancellation and deadlines
are supported; use `errors.Is` with `context.Canceled`,
`context.DeadlineExceeded`, or `testkit.ErrEventProbeClosed` to inspect failures.
Failures include the expected type and predicate description, plus the last
unmatched event's type and value, or an explicit indication that nothing arrived.

The probe also registers `Close` with `t.Cleanup`, including when the test ends
before calling `Wait`. `Close` is safe to repeat and unblocks a pending wait.
A recorded match is retained even if cancellation or cleanup follows it.

The probe retains at most one match and one unmatched event. Its callback never
sends on a channel or waits for a reader, so publishing a burst before `Wait`
cannot fill a mailbox. Publication remains synchronous. Predicates must return
promptly and support concurrent calls. Cleanup does not wait for an in-progress
predicate, and callbacks captured before cleanup cannot change the closed probe.
