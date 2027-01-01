# F9-US1: Wait for readiness and classify termination

Feature: [F9 - TestKit condition and membership waits](../testkit-waits.md).
Status: **current**. Role: test author.

As a test author, I want to wait on observable readiness or a requested member ID
without fixed sleeps, so I can observe success and diagnose cancellation or
timeout through classifiable errors.

## Preconditions and flow

1. Supply a valid context and a synchronous predicate that returns. Call
   `AwaitCondition` with a timeout and optional diagnostic prefix.
2. An active context permits immediate evaluation. An unmatched condition polls
   with a 20 ms waiting interval, also waking for context completion.
3. Caller or derived timeout context termination observed before or after
   evaluation takes precedence over a matching predicate. Caller cancellation
   or deadline wins even before propagation into the derived context. Otherwise
   a match returns nil.
4. Classify failure with `errors.Is(err, context.Canceled)` or
   `errors.Is(err, context.DeadlineExceeded)`. The first optional message replaces
   the diagnostic prefix without losing the cause.
5. Resolve the readiness or membership cause and explicitly start another wait
   with a suitable context and timeout if needed.

Nonpositive condition timeouts default to one second; an earlier parent deadline
still limits the wait. `AwaitConditionAsync` is a blocking Background wrapper.
For membership, supply an object implementing `ContainsMemberID(string) bool`
to `ExpectMemberToExist`; it polls that exact ID, defaults nonpositive timeouts
to ten seconds and reports missing-member deadlines with the ID in the diagnostic.

## Failure and recovery boundaries

Callbacks execute synchronously. Cancellation cannot interrupt a blocked callback,
and the helper must wait for it to return. Async and membership wrappers have no
caller cancellation context. Callers needing cancellable membership waits can
use `AwaitCondition` with their own context and lookup predicate. Helpers do not
repair the condition or establish cluster topology consensus.

## Evidence

The [feature page](../testkit-waits.md) maps owning source, the three registered
Go ports and seven exact Go test declarations (six condition declarations and
one member declaration). The [story manifest](features.json)
records their paths, framework `go`, evidence type `direct` and supported outcomes.
Condition tests observe readiness, timeout, terminal context and termination
during a match. `TestAwaitConditionTerminalDuringMatch` gates derived cancellation
and observes both caller causes with default/custom diagnostics before propagation,
without a wall-clock deadline. The member test observes a controlled ID map and
diagnostics.
Existing helper-boundary coverage is retained without duplicate tests.

This is inspected source, not an execution receipt. Live cluster convergence,
blocked-callback interruption and elapsed default-timeout durations have no mapped
behavioral proof here. Structural validation and ordinary native quality remain
separate candidate checks.
