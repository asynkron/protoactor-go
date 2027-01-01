---
title: "Cluster requests could share actor lookup and retry logic"
summary: "Request and RequestFuture repeat the same steps when an actor lookup fails. A shared helper could handle those retries while keeping delivery behavior separate. Request waits for a response and retries certain delivery failures, while RequestFuture returns immediately after sending and never retries a later delivery failure."
component: "Cluster retries"
---

# Cluster requests could share actor lookup and retry logic

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `cluster.DefaultContext`.
Task: fk219, Architecture Proposals, 2026-12-24.

## Evidence and scope

Build rechecked owning source at `d0daf4cd34ee00ef3a41b716c9f2b54eebc157a9`.
[Request](../../../../cluster/default_context.go#L40),
[RequestFuture](../../../../cluster/default_context.go#L154) and
[getPid](../../../../cluster/default_context.go#L209) are unchanged from
Investigation's `5c25111f3286de693c6af3f4d670813b6a1b6802`. Build's live
gopls overview returned `state=ok`, with complete method ranges 40-151,
154-205 and 209-236 respectively. Direct source reads show repeated PID lookup,
nil-lookup retry bookkeeping and retry metric construction interleaved with
different delivery policies. The concern is the review burden of maintaining
those shared steps without accidentally unifying delivery behavior. No current
bug, runtime reproduction, speedup or allocation improvement is established.

Investigation's Project Health cluster/files observation at its revision,
generated `2026-12-24T14:23:54.965123846Z`, reports file maximum complexity 26,
cyclomatic complexity 21 and nesting 5 for `default_context.go`. The observation
is partial, with Go-version and Makefile-parser warnings. These are retained
file-level prioritization signals, not fresh measurements of the Build revision,
method-specific scores or proof that extraction would help.

The bounded proposal inventory contains the
[Kubernetes mapping](kubernetes-pod-member-mapping.md),
[OpenTracing span ownership](opentracing-receive-span-ownership.md) and
[remote decoding/dispatch](remote-batch-decoding-and-dispatch.md) evaluations.
None owns this boundary. ADRs 0001-0007 concern persistence/passivation,
extension finalization, actor benchmark manifests, profile evidence, telemetry,
linked captures and fact staging. Build checked the newer ADRs 0004 and 0007;
they do not supersede this concern. [ROADMAP.md](../../../../ROADMAP.md) makes no
new commitment to this extraction.

The [fk54 audit](../../../compliance/cluster-runtime-performance-audit.md) and
[request ownership rule](../../../rules/cluster-request-ownership.md) provide
the existing cache, throttle and lock-lifetime constraints. The owning fk54 task
reports closed; its deliberately retained retry/metrics repetition is neither
an outstanding repair nor approval of extraction. Build's current open task
inventory (seven records, one complete page) has no separate matching owner:
fk217 concerns profile summaries, fk189/fk213 supervision and its scope decision,
fk185 actor lifetime, and gh1250/gh1144 other concerns. This is a bounded dated
check, not a claim about all future work. fk54 is context, not a dependency.

## Proposed direction and alternatives

Evaluate the smallest package-private shared owner for PID acquisition and
failed-lookup retry bookkeeping, reusing `getPid` and existing types. Keep
delivery waiting, response precedence, delivery-error classification and stale
PID removal visibly owned by `Request`; keep the immediate future return
visibly owned by `RequestFuture`. Retain each call's options and sender context.
The helper signature and any internal result shape remain undecided until a
concrete diff shows clearer ownership. A generic retry engine, new interface or
framework is unnecessary for this evaluation.

Retaining the explicit paths is a valid alternative: their ordering is local
and their differences are easy to inspect. Reject sharing that merely moves
nesting, fragments the retry loop, duplicates state or hides the point where a
future is returned. Sharing metric attribute construction alone is a narrower
alternative only if a concrete candidate improves clarity without obscuring
when or why each instrument is updated. Fewer lines alone do not decide this.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Call configuration | Apply options to a per-call configuration. Preserve public options, errors, message and sender context; do not capture one caller's configuration in a shared default. |
| Lookup | Both methods check context completion and the retry limit before acquiring a PID. A nil PID invokes synchronous `RetryAction(counter)`, uses its returned counter, then records the enabled retry metric and continues. Preserve that order and the retry-limit error. |
| Delivery in Request | Wait for the future result. A non-nil response exits before error classification, preserving response-before-error precedence. With no response, actor/remote timeout and dead-letter errors invoke RetryAction, then conditionally remove the attempted PID with RemoveByValue, then record the enabled retry metric and retry. Other errors exit. |
| Delivery in RequestFuture | After a non-nil PID, return the first sender future with nil method error without waiting for its result. Only nil lookup is retried here; a later future failure does not trigger a resend or delivery-driven cache eviction by this method. |
| Cache safety | Keep acquisition/caching in getPid and preserve conditional stale-PID removal in Request. A concurrently replaced PID must survive failure of an earlier attempted PID. |
| Timeouts | Each method has a timeout context checked between attempts. Lookup and RetryAction are synchronous; Request waits for a future with the original full TTL on every send, rather than a remaining deadline budget. RequestFuture also passes the full TTL and returns before completion. Preserve this behavior without claiming an end-to-end deadline or adding cancellation/backoff policy. |
| Observability | Preserve debug logging guards, context-scoped configured error/warning log budgets and event order. getPid records enabled resolve duration on cache misses, with system/kind labels. Retry metrics use system/kind/message type. Only Request records final request duration with its last PID source and emits the final context-timeout warning; RequestFuture does neither. Preserve enabled checks, labels and counting, not just metric names. |

## Evaluation that can support or reject sharing

Reuse the owner-boundary cases in
[default_context_test.go](../../../../cluster/default_context_test.go):
`TestDefaultContextFailedRequestPreservesReplacement` observes cache survival
after replacement at the actual send boundary; `TestDefaultContextRequestLogBudget`
observes configured aggregate logging, context isolation and period reset under
fake time. Its fake-clock timer drain is harness cleanup, not a product latency
assertion. Reuse `TestCluster_Call` in
[cluster_test.go](../../../../cluster/cluster_test.go) for existing result/error
coverage. None of these tests was run in this delivery.

A future candidate should fill only material gaps at the DefaultContext owning
boundary, using controlled lookup and actor response completion. Distinguish a
nil lookup followed by successful resolution, a retryable delivery failure
followed by an independently expected result in Request, and a returned
RequestFuture whose controlled later failure leaves the cache and observable
delivery outcome consistent with no resend. Include retry-limit/ordering and
full-TTL behavior only where existing coverage is insufficient. Assert literal
expected results/errors and cache effects with explicit readiness/completion;
do not test a private helper in isolation, rely on private call counts, add
arbitrary wall-clock thresholds or repeat codec/transport tests.

Support sharing only when a concrete diff makes lookup ownership easier to
review, keeps the asymmetric delivery exits visible and preserves these
independent outcomes and observability. Reject it if any preserved behavior
changes, useful tests must be weakened, policy becomes implicit, or indirection
outweighs the removed repetition. Any CPU/allocation benefit remains unmeasured;
the core no-degradation requirement from the fk54 compliance context still
applies to a future runtime candidate. This document supplies no global
performance guarantee.

## Delivery and remaining decision

This delivery adds only this evaluation proposal. It introduces no runtime,
API, wire, dependency, telemetry or timeout/backoff policy change and no tests or
proof scripts. No ADR or C4 architecture-view update is needed because no
component relationship or durable implementation decision changes. Existing
prevention guidance remains applicable without amendment. No Faktorial Runtime
Notes section was supplied for this task.

The reviewer can trace each behavior above to the linked owning source and
decide whether a future concrete extraction is worth evaluating. Acceptance of
this proposal does not accept that extraction. Ordinary native `run-quality`
targeting review owns lint/tests through the Windows `make.cmd` entry point,
including Consul preparation where required. No local test, lint, typecheck,
quality or benchmark execution is claimed; native acceptance remains pending.
