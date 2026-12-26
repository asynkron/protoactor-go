# Predictable supervision retries

Feature **F5** lets an actor application developer space failing-child restart
requests with predictable delay progression and bounded duration arithmetic.
This is background Go library behavior with no HTTP routes or standalone UI.
The current story is [F5-US1](user-stories/F5-US1.md); see the
[inventory](README.md) for manifests and identity policy.

Updated for the [supervision parity and API migration](../changes/supervision-dotnet-parity.md)
on 2026-12-27, building on merged change `5be4d348`.

## Configuration and restart progression

Before spawning the supervising actor, configure its Props with
`actor.WithSupervisor(actor.NewExponentialBackoffStrategy(backoffWindow, initialBackoff))`.
`WithSupervisor` stores the strategy used to supervise that actor's children.
The constructor returns a `SupervisorStrategy`; its `HandleFailure` implementation
uses the failing child's restart statistics to schedule a restart request.

For each failure:

1. Check recorded failures at the current time. For a positive `backoffWindow`,
   a failure is active only if its age is strictly less than the window. If none
   is active, clear history before recording the new failure. A failure exactly
   at the window boundary is inactive. If any failure remains active, retain
   the entire accumulated count, including older entries. A zero window resets
   the count on each failure. Use `actor.UnlimitedRetryWindow` to retain all history.
2. Record the new failure and calculate `failureCount * initialBackoff`, truncating
   initialBackoff to whole milliseconds before multiplication.
   Non-positive `initialBackoff` contributes zero before jitter. Despite the
   public API name, this is arithmetic progression, not exponential doubling.
3. Add uniformly random jitter sampled in whole milliseconds from 0 through 499.
   Multiplication and jitter addition each saturate at the maximum
   `time.Duration`, `1<<63 - 1` nanoseconds, instead of overflowing.
4. Schedule one callback for that delay. When delivered, it logs the failure
   and calls `Supervisor.RestartChildren(reason, child)` for the failing child.

For example, an initial backoff of 3 seconds gives counts 1, 2 and 3 delays of
3, 6 and 9 seconds respectively, each plus 0-499 ms jitter. After a positive
window of inactivity the next failure starts at count one. Each failure
schedules its own callback: pending restarts are neither cancelled nor coalesced.
There is no finite retry limit in this strategy. Non-positive initial delay
still permits jitter; zero jitter can schedule an immediate callback.

## Ownership and limits

The existing `actor-runtime` slice owns these Go entry points in the
[backend manifest](backend-entry-points.json):

| Source | Responsibility |
| --- | --- |
| [strategy_exponential_backoff.go](../../actor/strategy_exponential_backoff.go) | `NewExponentialBackoffStrategy` constructs the strategy; `HandleFailure` updates history, calculates the bounded delay and schedules a child restart. |
| [child_restart_stats.go](../../actor/child_restart_stats.go) | Records failure times, counts active failures and clears history. |
| [props_opts.go](../../actor/props_opts.go) | `WithSupervisor` registers the selected child supervision strategy on Props. |

Configure the supervising actor's Props before spawning. Inactivity affects
the count on the next failure; it does not cancel already scheduled callbacks.
The delay is a scheduling delay, not a guarantee of exact wall-clock recovery
time. Real timer delivery, end-to-end actor recovery, concurrent failures and
random-distribution statistics are outside this entry's mapped test coverage.

## Reviewed evidence

The following exact Go declarations in
[strategy_exponential_backoff_test.go](../../actor/strategy_exponential_backoff_test.go)
are direct story evidence at the strategy-to-supervisor boundary:

| Declaration | Observable outcome supported |
| --- | --- |
| `TestExponentialBackoffStrategy_DelaysAndInactivity` | No early restart, 3/6/9-second progression at jitter endpoints, inactivity reset and one restart per scheduled failure. |
| `TestExponentialBackoffStrategy_PendingFailures` | Two pending failures restart the expected child independently at one and two seconds, with no early or extra restarts. |
| `TestExponentialBackoffStrategy_DurationBounds` | Restart timing for non-positive initial delay, delays above the 32-bit nanosecond limit, multiplication overflow and jitter-addition saturation. |
| `TestExponentialBackoffStrategy_FailureCount` | Restart timing reflects reset at the inactivity boundary, whole-history retention when any failure is active, zero-window reset and explicit unlimited-window retention. |

These tests replace the clock, timer delivery and jitter endpoints while using
the production strategy and a supervisor that records restart requests. Literal
delay expectations and checks immediately before and at the due time protect
observable behavior without sleeps or machine-speed thresholds. Retain this
coverage; no duplicate behavior test is needed for the documentation update.

The tests were inspected as source; no executed result is claimed here.
Public Props registration and uniform jitter sampling are source-reviewed.
Native manifest validation checks metadata, paths, joins and ownership.
Independent candidate validation and ordinary native quality provide separate
acceptance evidence.
