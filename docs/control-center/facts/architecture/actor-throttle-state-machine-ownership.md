---
title: "Both actor throttle constructors could share counting and reset logic"
summary: "NewThrottle and NewThrottleWithLogger duplicate the counter, timer and rules for when the throttle closes and reopens. NewThrottleWithLogger could adapt its optional callback and call NewThrottle, reducing the risk that the two implementations drift apart. Each throttle would keep its own counter and pass through the supplied logger, including nil."
component: "Actor throttling"
---

# Both actor throttle constructors could share counting and reset logic

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `actor.NewThrottle` and `actor.NewThrottleWithLogger`.
Task: fk479, Architecture Proposals, 2026-12-27.

## Evidence and scope

The closed Project Health reports fk436 and fk478 already record this
consolidation direction. This proposal retains their evaluation in the
repository; it does not claim a new discovery or an implemented fix. fk436
verified source at `30039d1e74d8071990748ed24420d365f97c5271`; fk478 verified it at
`e742fd1ec5d67ba476d4d76f5bc0c62b2f06218e`. Their closure is report completion,
not acceptance of a runtime change.

At the latter revision,
[NewThrottle](https://github.com/asynkron/protoactor-go/blob/e742fd1ec5d67ba476d4d76f5bc0c62b2f06218e/actor/throttler.go#L28-L65)
and
[NewThrottleWithLogger](https://github.com/asynkron/protoactor-go/blob/e742fd1ec5d67ba476d4d76f5bc0c62b2f06218e/actor/throttler.go#L68-L105)
duplicate the bypass, atomic counter, asynchronous timer, reset and valve
selection. Only callback adaptation differs. Investigation's live gopls
returned seven symbols with complete constructor bodies and no truncation,
document fingerprint
`sha256:65861a5f3c96ac4dd956dd244d443e8f47212bb3019c7da1a78e54043e364220`.
Build reread both bodies at `71e4fbc95df6e2e13c0fd80a4cb1f77fd46fd698` and
confirmed that the intervening commit changes only unrelated evidence files.
The concern is maintenance drift when one copy changes without the other;
no runtime defect, performance gain or measured maintenance improvement is
established.

Project Health supplied the nomination, not acceptance evidence. fk478 records
partial published measurements at its source revision, generated
`2026-12-27T15:30:30.411080403Z`, with Go-version and Makefile-parser warnings.
Investigation's architecture observation was marked stale. Neither those scores
nor the reports' duplication rankings are current performance measurements.

Investigation checked seven architecture proposals, ADRs 0001-0013 and a
complete current open-task page without finding an owner for this boundary.
Build's bounded proposal inventory still contains the same seven documents;
its throttle/rate-limit scan of proposals and ADRs found only the
[cluster lookup proposal](cluster-request-lookup-retry-ownership.md), which
concerns a different throttle constraint. These dated checks do not establish
repository-wide absence. fk436 and fk478 are provenance, not dependencies or
implementation authority.

## Proposed direction and alternative

Evaluate having `NewThrottleWithLogger` adapt its optional callback and delegate
to `NewThrottle`, leaving one owner for counting, reset and valve transitions.
The adapter would pass the exact supplied logger, including nil, to a non-nil
callback. A nil callback must remain safe. Keep the existing public signatures
and per-construction state; no interface, shared global counter or dependency
is needed.

Retaining both explicit implementations is a valid alternative. Prefer it if
delegation hides callback or reset semantics, adds more indirection than useful
ownership, or requires timer/concurrency policy changes. Fewer lines alone do
not justify consolidation. This proposal authorizes evaluation only; accepting
the document does not authorize implementation.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Bypass | A nonpositive period returns an always-Open valve without starting a timer or invoking a callback. |
| State and thresholds | Each construction owns an independent atomic counter. For positive periods, each call increments it; return Closing when the count equals the supplied limit, Closed above it and Open below it. Preserve this comparison behavior for zero and negative limits too. |
| Timer and reopening | The first event of a counting window starts the asynchronous timer. Reopening has no exact wall-clock guarantee. Preserve the existing timer lifetime and concurrency policy. |
| Callback ordering and count | On timer completion, atomically reset the counter before invoking the optional callback. Invoke it only when the captured count exceeds the limit, passing captured count minus limit. Callback work must not delay the reset. |
| Logger and API | Preserve both public signatures and the exact logger identity, including nil, delivered to the logger callback. Nil callbacks remain safe in both constructors. |

## Evaluation that can support or reject consolidation

Reuse [TestThrottler](../../../../actor/throttler_test.go), which checks Open,
Closing and Closed and waits for callback completion before checking reopening.
It does not assert the callback's excess count or logger identity. Reuse
`TestThrottler_NonPositivePeriodAndNilCallbackDoNotPanic` in
[safety_test.go](../../../../actor/safety_test.go#L261): it covers nonpositive
periods through both entry points and positive-period nil-callback use through
`NewThrottle`. Its reopening check polls real time; it does not establish
deterministic coverage of every invariant or positive-period logger callbacks.
These are source observations; no tests ran during this delivery.

A future candidate should inspect coverage first and add only missing
independent behavior checks at the public constructor boundary. Use literal
expected valve sequences and excess counts through both constructors, exact
supplied logger identity including nil, nil callback safety, independent
instances and reset-before-callback behavior. Use controlled progression or
explicit callback readiness/completion and release barriers where needed;
a harness deadline may bound a hang, but arbitrary speed assertions, sleeps,
source-shape checks, private helper call counts and duplicate scenarios do not
prove these contracts. Do not copy the state machine into a mock or compute
expected results with the implementation under test. If deterministic evidence
would require changing timer/concurrency policy, reject or separately reassess
that expansion before implementing this direction.

Support consolidation only if a concrete diff makes the single state owner
clearer while preserving these observable outcomes and useful existing coverage.
Reject it if logger identity, thresholds, excess counts, isolation or reset
ordering changes, or if delegation obscures semantics. Performance and allocation
benefits remain unmeasured and are not acceptance claims for this proposal.

## Delivery and remaining decision

This delivery adds one evaluation proposal. No runtime, test, API, dependency,
timer policy, accepted ADR or architecture model changes are required. No code
proof script or new prevention rule is required for this documentation scope.
No Faktorial Runtime Notes section was supplied. Review decides whether this
bounded direction is useful for a later concrete candidate.

Ordinary native `run-quality` targeting review owns lint and full-suite tests
through Windows `make.cmd quality`, including Consul prerequisites. No local
lint, test, build, typecheck or benchmark execution is claimed; native acceptance
remains pending.
