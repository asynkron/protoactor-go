# TestKit condition and membership waits

Feature **F9** lets test authors wait for observable readiness or a requested
member ID and classify success, cancellation and deadline outcomes. This is
background Go library behavior with no standalone UI or HTTP routes. The current
story is [F9-US1](user-stories/F9-US1.md); see the [inventory](README.md).

Reviewed against source on 2027-01-01, including merged changes `040f3d40`
(#1499) and `6d2d69ee` (#1660). The adjacent
[change note](../changes/testkit-condition-membership-waits.md)
records the earlier comparison; this review does not import historical execution
claims or expand .NET parity.

## Waiting, termination and recovery

1. Call `AwaitCondition(ctx, condition, timeout, message...)` with a valid
   context and a synchronous `func() bool` predicate. A nonpositive timeout
   defaults to one second. The derived context also respects an earlier parent
   deadline.
2. With an active context, evaluate immediately. If unmatched, wait for the
   20 ms polling interval or context completion, then repeat. Polling is an
   intent, not an exact scheduling or return-latency guarantee.
3. Check both the caller context and derived timeout context before and after
   each evaluation. Observed caller cancellation or deadline wins even when
   that evaluation returned true and cancellation has not yet propagated into
   the derived context. A match with neither context observed terminal returns nil.
4. On failure, return a diagnostic wrapping `context.Canceled` or
   `context.DeadlineExceeded`. Use `errors.Is` to classify the cause. The default
   prefix describes cancellation or the configured timeout; the first optional
   message replaces the prefix while retaining the wrapped cause. Additional
   optional messages are unused. An earlier parent deadline may terminate before
   the duration named in the default timeout diagnostic.
5. Resolve the readiness failure or cancellation cause and explicitly start a
   new wait if appropriate. The helper does not repair the condition or retry
   the operation that should make it ready.

`AwaitConditionAsync(condition, timeout, message...)` delegates with
`context.Background`. Despite its name, it blocks, starts no goroutine and
accepts no asynchronous predicate. Both helpers evaluate synchronously: a blocked
callback must return before cancellation can make the helper return. Predicates
must arrange their own bounded work if needed.

`ExpectMemberToExist(members, memberID, timeout)` accepts an object implementing
`ContainsMemberID(string) bool`. It delegates to `AwaitCondition` with Background
and a predicate for that exact ID; nonpositive timeouts default to ten seconds.
Missing-member errors name the ID and timeout and wrap DeadlineExceeded. The
signature has no caller cancellation context. Callers needing cancellation can
use `AwaitCondition` with their own membership predicate and context. Presence
here means only what the supplied lookup reports, not topology consensus or
durable cluster convergence.

## Ownership and entry points

The [backend manifest](backend-entry-points.json) registers the `testkit` slice
and Go ports `AwaitCondition`, `AwaitConditionAsync` and `ExpectMemberToExist`.
No HTTP routes are involved.

| Source | Responsibility |
| --- | --- |
| [await.go](../../testkit/await.go) | Immediate synchronous evaluation, polling, timeout default, termination precedence, wrapped diagnostics and blocking Background wrapper. |
| [cluster_helpers.go](../../testkit/cluster_helpers.go) | Minimal membership lookup interface, requested-ID predicate, ten-second default and member diagnostic. |

## Reviewed evidence and limits

These exact Go declarations in [await_test.go](../../testkit/await_test.go)
provide direct helper-boundary story evidence:

| Declaration | Observable contract |
| --- | --- |
| `TestAwaitConditionImmediateSuccess` | Immediate success with positive and nonpositive timeout arguments. |
| `TestAwaitConditionStateChange` | Explicit readiness synchronization and atomic state change satisfy a polling wait. |
| `TestAwaitConditionTimeout` | The blocking Async wrapper returns DeadlineExceeded and default/custom prefixes. |
| `TestAwaitConditionTerminalContext` | Already canceled/expired contexts skip evaluation and retain causes/custom prefixes. |
| `TestAwaitConditionCancellationWhileWaiting` | Explicit synchronization cancels a waiting condition with cause and diagnostic preserved. |
| `TestAwaitConditionTerminalDuringMatch` | Caller cancellation and deadline during a true-returning callback win while derived cancellation is gated; both causes and default/custom diagnostic prefixes are preserved. |

[`TestExpectMemberToExist`](../../testkit/cluster_helpers_test.go) uses a controlled
ID map to observe requested-ID success with positive/nonpositive timeouts and
missing-ID deadline diagnostics. It does not exercise a live cluster.

Existing tests protect real helper outcomes without elapsed-speed assertions;
no duplicate documentation tests are added. Nonpositive success cases demonstrate
argument compatibility, not the elapsed one/ten-second defaults; those values are
source-reviewed. The first-message-only rule and synchronous blocked-callback
limit are also source-reviewed. No mapped test proves live membership convergence
or interruption of a blocked predicate.

These are inspected source and test-source references, not execution receipts.
Native feature validation checks metadata, paths, joins and ownership. Independent
candidate validation and ordinary native quality supply separate acceptance
evidence.
