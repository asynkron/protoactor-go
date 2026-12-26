# Supervision parity, migration and verification (fk417)

## Reference and scope

Revalidated before editing from clean Go base
`bab6e8008cb9b0b1e63d2196eb15bbd81c467af2` against .NET
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`, rather than the earlier dirty-tree
comparison. No later checkout change had implemented the missing APIs. Existing
backoff regression tests already covered most delay requirements and are reused.
The changes cover one coherent supervision capability; no remote protocol or
cluster placement behavior changes.

## Public API migration

Reason-only `DeciderFunc` and `NewOneForOneStrategy` / `NewAllForOneStrategy`
remain source compatible. Choose a child-aware constructor when PID matters:

```go
strategy := actor.NewOneForOneStrategyWithChildDecider(10, 10*time.Second,
    func(child *actor.PID, reason interface{}) actor.Directive {
        if child.Equal(optionalWorker) {
            return actor.StopDirective
        }
        return actor.RestartDirective
    })
```

Replace a retry window of `0` with `actor.UnlimitedRetryWindow` when the intent
was to count all history since reset. This applies to `NumberOfFailures`, both
retry-strategy constructors (including their child-aware variants), and the
first argument of `NewExponentialBackoffStrategy`. Zero now counts no failures
at nonnegative ages. In backoff it resets the count to one for each new failure.
Positive windows still exclude the older boundary; threshold exhaustion clears
history. A retry limit of zero still stops immediately, regardless of window.
The default remains 10 retries in 10 seconds.

Custom supervisors and custom restarting strategies must migrate together:

```go
// Old: supervisor.RestartChildren(children...)
supervisor.RestartChildren(reason, children...)

// Custom Supervisor implementation:
func (s *Supervisor) RestartChildren(reason interface{}, children ...*actor.PID) {
    for _, child := range children {
        process, _ := s.System.ProcessRegistry.Get(child)
        process.SendSystemMessage(child, &actor.Restart{Reason: reason})
    }
}
```

Pass `nil` for an explicit restart without a failure cause. Existing
`&actor.Restart{}` remains valid. Positional struct literals must account for
the new field; named literals are preferred. The cause retains its original
Go value identity through the system message. `Restarting` remains empty and
does **not** expose the cause to Receive. Guardians cannot enumerate siblings;
configure all-for-one on a parent actor's Props via `WithSupervisor`.

Actors can implement standard `io.Closer` (`Close() error`). Each producer call
must return a fresh incarnation with fresh resources. The sequence on restart
is lifetime cancellation, `Restarting`, child shutdown and termination delivery,
Close, replacement production, `Started`. Receive timeout cancellation still
precedes Close. Final termination calls Close after `Stopped` and before
watcher/parent notification; the runtime also attempts cleanup if `Stopped`
panics, preserving the existing extension-finalization guarantee. Ordinary
actors need no extra method.

Close is attempted once per incarnation, including when replacement production
panics. A Close error or panic logs an Error, emits `Stopped` and terminates
without producing a replacement. Close is not retried. After restart cleanup
failure, `Stopping` is not replayed: `Restarting` and child shutdown already
completed. On ordinary stop a cleanup failure is logged and termination
continues. Close must finish without waiting for the actor's own mailbox.
Lifecycle-handler panic behavior otherwise remains unchanged (ADR 0002).

Info-level decision logs now include `action`, `child` and `reason` for effective
ResumeDirective, RestartDirective and StopDirective, including retry-exhaustion
Stop. The existing SupervisorEvent payload/publication stays intact. Escalate
forwards the original reason/message and has no local decision log or event.

## Traceability matrix

All .NET links below point to the exact pinned revision. **Execution status for
every row at Build handoff: pending native run-quality; no local tests or lint
were run.** Authored tests are coverage, not passing evidence. Review must use
the verifier's candidate revision, named case results, commands and blockers.

| Requirement | Go implementation | Pinned .NET reference | Executable tests required by native quality |
| --- | --- | --- | --- |
| 1. Linear backoff, jitter and units | `actor/strategy_exponential_backoff.go` | [ExponentialBackoffStrategy.cs, HandleFailure](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/ExponentialBackoffStrategy.cs#L29) | `TestExponentialBackoffStrategy_DelaysAndInactivity`, `TestExponentialBackoffStrategy_PendingFailures`, `TestExponentialBackoffStrategy_DurationBounds`, `TestExponentialBackoffStrategy_FailureCount`; injected clock/timers and 0/499 jitter, units above 32-bit nanoseconds, millisecond truncation, expiry, overflow. |
| 2. Child-aware decisions and original reason | `actor/supervision.go`, `strategy_one_for_one.go`, `strategy_all_for_one.go` | [Supervision.cs, Decider](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/Supervision.cs#L23), [BaseSupervisorStrategy.cs, HandleFailure](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/BaseSupervisorStrategy.cs#L39) | `TestSupervisionChildDeciders` (both strategies and legacy adapters), `TestSupervisionSiblingLifecycles`, `TestDotNetSupervisionParity`. |
| 3. Empty, unlimited, positive windows; retry budget | `actor/child_restart_stats.go`, both retry strategies | [RestartStatistics.cs, NumberOfFailures](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/RestartStatistics.cs#L28), [BaseSupervisorStrategy.cs, ShouldStop](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/BaseSupervisorStrategy.cs#L80) | `TestRestartStatisticsWindows`, `TestSupervisionRetryWindows`, `TestDefaultSupervisionRetryThresholdAndExpiry`, `TestExponentialBackoffStrategy_FailureCount`, `TestDotNetSupervisionParity`. |
| 4. Restart cause through actual failure recovery | `actor/messages.go`, `actor_context.go`, `guardian.go`, all four restarting strategies | [ISupervisor.cs, RestartChildren](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/ISupervisor.cs#L17), [ActorContext.cs, RestartChildren](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Context/ActorContext.cs) | `TestSupervisionFailureRestartMessage` observes delivered Restart after real actor panic for root, guardian and parent; `TestSupervisionSiblingLifecycles` checks the same cause on both restarted siblings. No lifecycle-cause claim. |
| 5. Cleanup before replacement | `actor/actor_context.go`, standard `io.Closer` capability documented on `Actor` | [ActorContext.cs, RestartAsync / DisposeActorIfDisposable](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Context/ActorContext.cs#L755) | `TestActorCleanupOrdering`, `TestActorCleanupFailureStopsWithoutReplacement`, `TestActorCleanupReplacementProducerFailure`: actual mailboxes, pending child shutdown, exactly once, no-contract actor, error/panic, producer re-entry. |
| 6. Decision logs and existing events | `actor/supervision.go`, both retry strategies | [OneForOneStrategy.cs, LogAction](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/OneForOneStrategy.cs#L39), [AllForOneStrategy.cs, LogAction](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Supervision/AllForOneStrategy.cs#L41), BaseSupervisorStrategy.cs | `TestSupervisionDecisionLogsAndEvents`: both strategies × Resume, Restart, Stop, exhausted-retry Stop and Escalate; asserts useful log context, reason identity, target selection and intentional log/event absence for escalation. |

## Runtime differences and limits

Go represents the nullable .NET retry window with a named duration sentinel.
Failure reasons remain arbitrary Go values rather than Exception-only values.
Go uses synchronous io.Closer rather than IDisposable/IAsyncDisposable.
Its explicit cleanup-failure policy stops instead of escalating disposal again;
the success-path ordering and resource ownership are equivalent. See
[ADR 0013](../adrs/0013-supervision-parity-and-incarnation-cleanup.md).

For supported nonnegative delays, backoff quantizes initialBackoff to whole
milliseconds before linear multiplication and adds 0–499 ms jitter. Go retains
saturation at maximum time.Duration and treats negative initial delay as zero;
it does not emulate .NET integer overflow or invalid timer durations. Saturation
tests intentionally extend beyond the .NET range. The existing exponential API
name is historical; timers are scheduling requests, not recovery deadlines.

The .NET source does not expose a controllable backoff clock/random source.
Native quality reuses its existing pinned peer build to execute equivalent
PID/reason-sensitive and zero/unlimited/expired-positive-window scenarios in
`cluster/testdata/gossip-dotnet/SupervisionParity.cs`. The Go runner is
`TestDotNetSupervisionParity` in `actor/dotnet_supervision_test.go`. The fixture
uses public strategy APIs without modifying .NET source. It does not claim a
cross-runtime timer, cleanup-failure or logging experiment; those Go contracts
have the owning behavioral tests in the matrix and static reference comparison.

## Native verification and test hygiene

Requested canonical command on Windows: `rtk .\make.cmd quality` (internally
`go run ./internal/quality`). This owns the same lint command as make lint:
`go run github.com/mgechev/revive@v1.15.0 -formatter unix ./...`.
It also owns service readiness (including Consul, etcd and ZooKeeper), full root
Go tests (`go -C . test -mod=readonly -json -vet=all -count=1 -p=1 -timeout=10m ./...`),
actor race acceptance and `GOARCH=386 CGO_ENABLED=0` backoff acceptance. The
pinned peer phase builds `GossipInterop.csproj` and runs the tagged
`TestDotNetSupervisionParity` alongside existing cluster scenarios. Exact
expanded commands, checked revisions and results belong to the native receipt;
none is claimed to have executed in the Build session. No environment blocker
has been observed by an acceptance run yet. Missing/failed/skipped required
cases remain unmet; an ordinary quality failure must be repaired before approval.

Deleted the old private shouldStop test, replacing wall-clock retry assertions
with public strategy outcomes for both strategies. Replaced the all-for-one
tests' sleeps, timeout-based absence and blocking observers with actual-mailbox
sibling scenarios using deterministic dispatcher completion. Replaced the
root-default event test that never exercised its configured child strategies
with per-directive strategy logs/events and real failure-to-restart coverage.
The old default ten-retry loop and observer helpers are replaced by the exact
controlled-clock default threshold/expiry case; the custom actor supervisor
test now completes and tears down through queued mailbox work.

The required naming scan covered actor, remote, cluster and testkit. Relevant
retry parameter/field naming now uses `maxRetries`; unrelated naming was left
outside this capability. New exported APIs have comments. Shared retry
accounting removes duplication; the bounded QuickDup scan's top three leads
were unrelated examples/providers and were left alone. There is no claim of
repository-wide duplicate cleanliness. No Faktorial Runtime Notes section or
additional compliance constraint was supplied for this task.
