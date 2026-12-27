# F5-US1: Space child restarts with predictable delay progression

Feature: [F5 — predictable supervision retries](../supervision-retries.md).
Status: **current**. Role: actor application developer.

As an actor application developer, I want to configure a child supervision
strategy so I can understand when repeated failures request child restarts,
including inactivity reset and duration limits.

## Preconditions and flow

1. Before spawning the supervising actor, configure its Props with
   `WithSupervisor(NewExponentialBackoffStrategy(backoffWindow, initialBackoff))`.
2. On each child failure, the strategy clears history only when no recorded
   failure is younger than the positive backoff window, then records the new
   failure. A zero window resets history; `UnlimitedRetryWindow` retains it. If any failure is active, the
   count includes the entire accumulated history.
3. Truncate initialBackoff to whole milliseconds, calculate `failureCount * max(initialBackoff, 0)` and add uniformly random
   whole-millisecond jitter from 0 through 499. Both arithmetic operations
   saturate at maximum `time.Duration` on overflow.
4. When each scheduled callback is delivered, log the failure and request
   `Supervisor.RestartChildren(reason, child)` for the failing child.

Expected outcome: counts 1, 2 and 3 with a 3-second initial backoff schedule
restart requests after 3, 6 and 9 seconds plus jitter. The public API name does
not imply exponential doubling. Each failure schedules its own restart request,
including while another restart is pending.

## Failure, recovery and evidence

A failure exactly at a positive window's older boundary is inactive. After
inactivity, the next failure starts at count one. Reset does not cancel pending
callbacks. Non-positive initial backoff contributes zero before jitter;
overflow saturates at `1<<63 - 1` nanoseconds. The strategy does not impose a
finite retry limit or coalesce restarts. Scheduling a callback does not establish
an exact wall-clock recovery time.

The [feature page](../supervision-retries.md) records owning source, registered
Go APIs and limits. The [story manifest](features.json) maps framework `go`,
`actor/strategy_exponential_backoff_test.go`, and the exact declarations
`TestExponentialBackoffStrategy_DelaysAndInactivity`,
`TestExponentialBackoffStrategy_PendingFailures`,
`TestExponentialBackoffStrategy_DurationBounds`, and
`TestExponentialBackoffStrategy_FailureCount` as direct evidence. They observe
restart requests with controlled time and jitter, including no early restart,
the expected child, pending failures, inactivity and saturated duration bounds.
This is inspected test source, not an execution receipt. Real timers,
end-to-end actor recovery, concurrent failures and random-distribution statistics
remain outside mapped coverage. Candidate manifest validation and ordinary
native quality remain separate acceptance checks.
