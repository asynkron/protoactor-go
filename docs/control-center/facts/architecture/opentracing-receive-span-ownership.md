---
title: "OpenTracing could separate message tracing from actor shutdown tracing"
summary: "ReceiverMiddleware manages two kinds of spans that finish at different times. A message span ends when its handler returns or panics, while an actor shutdown span normally stays open from Stopping through Stopped. Separate cleanup code could make that distinction easier to preserve."
component: "Actor tracing"
---

# OpenTracing could separate message tracing from actor shutdown tracing

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `actor/middleware/opentracing`, specifically `ReceiverMiddleware`.
Task: fk92, Architecture Proposals, 2026-12-23.

## Evidence and scope

The Investigation nominated `receivermiddleware.go` from Project Health's
complexity 22 / nesting 6 observation. Its reported published revision was
`48d694c100ba53d5d1589c87bcee32dcc728e698`, with partial Go-version/parser
warnings. These scores are a prioritization lead, not proof of a defect,
maintenance cost or performance regression.

Investigation inspected source at
`fd022e45e73b2fb5652b0363ab89e1523f5ac520`. Build rechecked the following
sources at `48d694c100ba53d5d1589c87bcee32dcc728e698`:

- [Receiver middleware](../../../../actor/middleware/opentracing/receivermiddleware.go)
  combines header extraction, startup parenting, message-span cleanup and two
  shutdown phases. Its production body is unchanged between those revisions.
- [Active span registry](../../../../actor/middleware/opentracing/activespan.go)
  and [stopping span registry](../../../../actor/middleware/opentracing/stoppingspan.go)
  key state by PID pointer. Stopping replacement finishes the previous span.
- [Lifecycle tests](../../../../actor/middleware/opentracing/receivermiddleware_test.go)
  now exercise real middleware synchronously for normal and panicking handlers.
  These tests were added after the Investigation source revision.
- [Tracing integration tests](../../../../actor/middleware/opentracing/tracing_test.go)
  cover shared Props, startup parent links, system isolation and restart.

The bounded duplicate check found no owning architecture proposal in the tracked
documentation inventory. The existing [instrumentation rule](../../../rules/instrumentation-lifetimes.md)
already states the lifecycle invariants. The only current ADR concerns persistence
and passivation, not this decision. Closed task fk61 owns the instrumentation
audit and its correctness/test-quality repairs; its
[report](../../../compliance/fk61-instrumentation-performance.md) is complementary
evidence, not a blocking dependency or work to repeat. The earlier fk72/fk65 fact
collection runs are not design proposals.

## Observed responsibility boundary

| Path | Span lifetime and owner in current source |
| --- | --- |
| Ordinary receive, including Started | Extract incoming context; Started can consume a captured spawn parent. Publish the receive span as active while invoking downstream, then finish it and clear active state on return or panic. |
| Stopping | Start an actor stopping span, optionally parented to the parent's stopping span, and retain it in the stopping registry. A child `stopping-handling` span finishes when the handler exits. Normal return retains the actor stopping span for Stopped; panic clears and finishes it during unwinding. |
| Stopped | Take and clear the retained stopping span before invoking downstream; finish it on handler return or panic. Absence of a retained span is allowed. |
| Extraction error other than missing context | Forward directly and return before lifecycle/span setup. Missing context instead continues through normal span creation. |

The concrete concern is that handler-scoped and cross-message ownership share
one closure with early returns and different deferred cleanup. A future cleanup
could accidentally give both spans the same lifetime. No current leak or wrong
trace is established by that structural observation.

## Proposed direction and alternatives

Evaluate a small package-private separation of message-span setup/cleanup from
Stopping/Stopped ownership. Keep dispatch and downstream invocation visible in
the receiver; each path should have one obvious cleanup owner. Prefer existing
registry operations and ordinary Go functions/defer over a new lifecycle object,
generic tracing interface or shared OpenTelemetry/OpenTracing abstraction.
Helper names and signatures are deliberately undecided until a concrete diff
can show that the ownership becomes easier to follow.

Retaining the current explicit branches is a valid alternative: they keep all
ordering local, avoid indirection and already have lifecycle tests. Reject
extraction if it merely moves nesting, distributes cleanup across callbacks or
makes the cross-message lifetime harder to review. A provider migration or a
unified tracing adapter is outside this proposal and would require separate
compatibility evidence. No speedup, allocation reduction or new dependency is
needed to justify this bounded readability evaluation.

Any candidate must preserve:

- The exported middleware API, downstream invocation exactly once with the same
  context/envelope/message, current ordering and propagation of the original panic.
- Extraction-error forwarding, missing-header behavior, span names/tags,
  incoming parent links and the existing tracer/provider contract.
- Startup parent consumption, restart behavior and shared Props isolation.
- Distinct handler and actor stopping lifetimes, including normal Stopping
  retention, panic completion, Stopped without prior state and replacement cleanup.
- PID-pointer identity across systems whose actors have equal address/ID;
  active and stopping registry ownership must not become string-keyed.
- Caller ownership of fallback spans returned outside an active handler.

## Evaluation that can support or reject extraction

Use the real middleware and mocktracer at the receiver boundary. Reuse
`TestReceiverMiddleware_SpanLifecycle`: it records actual callback entry, checks
envelope identity, catches the exact handler panic, and inspects finished span
identity after synchronous middleware completion. Normal Stopping followed by
Stopped supplies an explicit completion boundary. Do not infer completion from
an initially empty map after asynchronous Stop, sleep for assumed ordering, or
test private helper shape/call counts.

For a future candidate, strengthen that owner-boundary case only where needed:
observe that the stopping span is absent from finished spans between successful
Stopping and Stopped, while its handling child has finished; after Stopped or a
Stopping panic, identify the expected finished span exactly once. Exercise a
real tracer extraction failure to verify unchanged forwarding and panic
behavior. Inspect replacement and missing-state branches for coverage before
adding cases. These are evaluation gaps, not claims that current tests failed.
Reuse the existing integration scenarios for parent links, system isolation and
restart rather than duplicating them at another layer.

Support extraction only if these independent behavior observations remain intact
and review can locate each cleanup owner and its lifetime directly in the diff.
Reject or revise it for changed parenting, premature/missing span completion,
double forwarding, swallowed panic, identity collision, or more fragmented
ownership. Passing tests alone would not demonstrate a readability improvement;
a lower complexity score alone would not establish preserved behavior.

## Delivery and remaining decision

This proposal changes no tracing runtime source, tests, provider or telemetry
schema. The existing instrumentation rule already
covers the general prevention lesson; no duplicate rule or ADR is introduced.
Accepting and implementing a future architectural decision is separate work.

No tests, lint, benchmark or acceptance command was executed by Build. The
current checkout contains `make.cmd` and a Makefile quality target, superseding
the Investigation's absence warning. Ordinary native `run-quality` targeting
review owns repository lint/tests and service preparation; its result remains
pending. No performance or global no-degradation assurance follows from this
proposal, and the future evaluation above has not been executed.
