# 0013: Preserve supervision context and close actor incarnations

Status: Accepted

## Context

Task fk417 aligns Go supervision with .NET source at
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Failures need child-sensitive
decisions, distinct empty/unlimited retry windows, an original restart cause,
decision logs, and cleanup before an actor is replaced. Existing actors and
reason-only deciders should remain usable. Actor recovery must not reuse a
resource-owning incarnation after cleanup has failed.

## Decision

Keep `DeciderFunc` and the existing constructors as typed compatibility wrappers.
Add `ChildDeciderFunc` and `NewOneForOneStrategyWithChildDecider` /
`NewAllForOneStrategyWithChildDecider`. Use the explicit duration constant
`UnlimitedRetryWindow` for unbounded history; zero is an empty retry window.
Both strategies use the same retry accounting function.

Require `Supervisor.RestartChildren(reason, pids...)` and add `Restart.Reason`.
Every built-in restarting strategy, guardian and actor parent preserves that
value. Keep `Restarting` as the existing empty lifecycle notification. A required
cause argument makes missing propagation in custom supervisors visible at compile
time instead of silently discarding context behind an optional interface.

Use the standard `io.Closer` contract on actors. Cleanup runs synchronously on
the owning mailbox after child termination, before replacement production, and
after `Stopped` on final termination. Mark cleanup attempted before calling
user code. Reset this marker only after replacement production succeeds.
A cleanup error or panic is logged and changes restart into final termination
without another cleanup attempt or replacement. Final-stop cleanup failures are
logged while termination proceeds. This deliberately fails closed instead of
repeatedly supervising disposal failures as .NET can do. Actor lifetimes remain
canceled through cleanup; extensions retain ADR 0002's separate finalization
contract.

Log effective resume/restart/stop decisions at Info with action, failing child
and original reason through the existing system slog logger. Publish the
unchanged SupervisorEvent once for those decisions. Escalation has no local
decision log/event; its parent owns the next decision.

## Consequences

Old reason-only deciders and ordinary actors need no adapter. Custom supervisors
must add and forward the cause argument. Users relying on zero as unlimited
must migrate to the named constant. Actors already implementing `Close` now
participate automatically; each producer invocation must create a fresh actor
with fresh resources. Close must not wait on its own mailbox. No asynchronous
cleanup interface or scheduler is introduced.

Backoff keeps its public historical name and safe saturating Go duration
arithmetic, while using linear progression and millisecond quantization.
Zero resets its failure count too; explicit unlimited retains it. These changes
and the cleanup failure policy are detailed in the
[migration and traceability report](../changes/supervision-dotnet-parity.md).

## Verification

Deterministic strategy and actual-mailbox scenarios cover the six requirements.
Canonical native quality owns execution, including the pinned .NET decider and
window fixture, lint, root-module suites, actor race tests and 386 backoff tests.
The report names exact tests and retains the distinction between authored
coverage and executed native results. No acceptance run occurred in Build.

ADR reservation: project `protoactor-go`, task `fk417`, request
`fk417-supervision-cause-windows-cleanup`, ID `13`, allocated 2026-12-26.
