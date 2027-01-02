---
title: "Profile reconciliation could separate collector rules from metric costs"
summary: "The quality adapter checks artifact identity, collector sampling and reconstructed stack costs in one function. Evaluate small private boundaries for collector expectations and per-metric reconciliation while keeping artifact admission explicit and cost validation independent of the summary producer."
component: "Test reports"
---

# Profile reconciliation could separate collector rules from metric costs

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `internal/quality`, specifically `reconcileProfile`.
Task: fk833, Architecture Proposals, 2027-01-02.

## Evidence and scope

Build inspected owning source at
`eadaf82ff94785abfe501fe2af3ad284cf08c9ad`. The reconciler and its tests are
unchanged from Investigation's `763f91165aa12443263b934429d154178d6bb925`.
[reconcileProfile at the inspected revision](https://github.com/asynkron/protoactor-go/blob/eadaf82ff94785abfe501fe2af3ad284cf08c9ad/internal/quality/profiles.go#L285-L401)
combines artifact reading and digest/size checks, profile parsing and schema
validation, collector-specific sampling expectations, CPU time consistency,
stack-cost reconstruction, adequacy checks and deterministic ranking comparison.
Live gopls `find_symbol` returned `state=ok`, one untruncated result at lines
285-401, with document fingerprint
`sha256:792062124872463a136c213196336ed849e759f1093f90eea4a3fc10177a8b54`.
Direct source inspection confirms the combined responsibilities.

The maintainability concern is that changing a collector rule or reviewing cost
attribution requires navigating several different validation responsibilities
inside one nested function. Separating them might make those rules easier to
review. No runtime defect, performance benefit or improved reviewability from a
particular decomposition has been established.

Closed evidence-only Health reviews fk790 (2027-01-01, revision
`52882c8209af27681f713b2608629e46a34bd389`) and fk360 (2026-12-26, revision
`30576a77c6ee97b138936a5e80fd6cd8047bea6f`) already report this concern.
Their partial Health measurements are historical inspection leads, not current
or function-specific scores. Both report Go 1.25/1.26 source-processing warnings
and an `examples/Makefile` parser warning; file maxima do not establish this
function's complexity score. This proposal relies on current owning source,
not on a fresh Health or performance measurement.

On 2027-01-02, Build inventoried all nine existing architecture proposals and
searched them and `docs/adrs/` for reconciliation ownership. No proposal owns
this decomposition. The
[sanitized evidence-receipt publication proposal](sanitized-evidence-receipt-publication.md)
delivered by closed fk397 owns artifact/receipt publication and explicitly keeps
reconciliation outside its shared mechanism. The
[quality package-completion proposal](quality-package-completion-ownership.md)
owns test-event lifecycle and diagnostics, a separate boundary.
The complete open task inventory contained five records: fk833, fk832, fk655,
fk649 and gh1250; none assigns a separate reconciliation implementation.
The complete closed exact `reconcileProfile` task search returned fk790, fk360,
fk397 and fk222. Closed fk222 delivered native profile integration and independent
reconciliation coverage. These are dated, bounded ownership checks, not claims
about all historical or future work, and none is a pending dependency.

Existing decisions remain authoritative:

- [ADR 0004](../../../adrs/0004-actor-profile-evidence.md) owns profile validity,
  sample semantics, sanitized output and private artifact cleanup.
- [ADR 0006](../../../adrs/0006-linked-actor-profile-captures.md) requires
  independent reconciliation of producer claims and distinguishes finalized
  captures from valid, adequate analysis. Reusing the producer's cost aggregation
  to calculate expected results would defeat this independent check.
- [ADR 0007](../../../adrs/0007-benchmark-fact-staging.md) separates sanitized
  staging from native fact activation. Reconciliation and retained quality
  receipts do not certify ingestion, checkpoints or publication lineage.

## Proposed direction and alternative

Evaluate the smallest package-private separation of collector expectations and
per-metric cost reconstruction/comparison, using ordinary Go functions and
existing types. Keep artifact reading, digest/size identity, parsing/schema
admission and fail-closed orchestration visible in `reconcileProfile`.
Collector expectations should keep supported kinds, native sample types/units,
periods and sampling metadata together. Per-metric reconciliation should keep
stack attribution, totals, adequacy and exact ranked-cost comparison together.
Keep the CPU count/time consistency check explicit at the boundary where native
CPU sampling has been validated. Signatures and any internal representation
remain undecided until a concrete diff demonstrates clearer ownership.

Keep reconstruction independent of the benchmark summary producer. Reuse of
existing data types, the pprof parser and `benchmark.PublicFunctionName` does not
authorize sharing expected-cost aggregation. Capture execution, run/revision
validation, cleanup, pprof display and receipt publication retain their existing
owners; this proposal assigns them no new responsibilities.

Retaining the current explicit code is a valid alternative. It keeps rejection
order and validation context local. Reject a decomposition that merely relocates
nesting, duplicates state, obscures rejection rules, or needs a framework, new
dependency or public API. Fewer lines or a lower complexity score alone would
not support it.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Artifact admission | Reject unreadable artifacts, digest/byte-count disagreement, invalid pprof data, unsupported summary schema/status and unsupported kinds. Preserve surrounding run/revision and capture-validity checks; moving internal reconciliation must not weaken them. |
| Native collectors | CPU requires 100 Hz with a 10,000,000 ns CPU period and `samples/count`, `cpu/nanoseconds` metrics. Memory requires a positive declared memory rate matching the artifact period, the existing forced-GC heap point and all four allocation/live-heap types. Block requires rate 1 ns, period 1 contention and `contentions/count`, `delay/nanoseconds`. Reject extra/missing metrics or mismatched sampling fields, periods, types and units. |
| CPU and cost arithmetic | Each CPU time value must equal its tick count times the period; reject negative counts and multiplication overflow. For every metric reject negative costs and total overflow. Keep metrics separate with exact totals and positive-record counts. |
| Stack attribution | The first frame encountered owns flat cost, including inline leaf attribution; an unknown leaf keeps that ownership. Deduplicate recursive/repeated sanitized function names within each sample for cumulative cost. Preserve unknown-stack and missing-function costs as `[unknown]`, and the existing public-name sanitization, including `[other]` for disallowed names. Never copy raw profile metadata into public evidence. |
| Adequacy | Require positive totals, at least 20 total CPU ticks, at least ten positive stack records for each allocation metric, and at least one for live-heap and block metrics. Inadequate or invalid evidence must not become accepted zero cost. These floors do not imply statistical confidence or a speedup. |
| Ranking | Reconstruct costs independently, sort by descending cumulative cost, descending flat cost, then ascending function name, and retain the first ten. Compare the entire claimed top list exactly, including order and tie cutoff; do not silently accept omitted, duplicated or invented rows. |
| Surrounding policy | Preserve capture scope, baseline behavior, source identity, private artifact lifetime and joined cleanup, sanitized evidence retention, and existing staging/publication distinctions. This proposal changes no acceptance or activation authority. |

## Evaluation that can support or reject separation

Reuse the existing deterministic owner-boundary cases in
[profiles_test.go](../../../../internal/quality/profiles_test.go):

- `TestProfileReconciliationRejectsAlteredEvidence` accepts independently
  specified CPU, memory and block costs, including inline, recursive and unknown
  stacks, then rejects changed artifact identity, metadata, totals, record
  counts, costs and ranked rows. Expected costs are not produced by the summary
  implementation under test.
- `TestProfileReconciliationRequiresNativeSamplingAndAdequacy` rejects wrong
  native types/periods, inconsistent CPU time, negative costs and an inadequate
  CPU capture even when supplied summary fields agree with the altered input.
- `TestProfileReconciliationTopTenBoundary` accepts the independently specified
  top ten of eleven equal-cost functions and rejects an incorrect name tie
  cutoff.

These are coverage observations, not newly passing results or exhaustive proof
of every invalid input. No tests are added, deleted or changed for this document.
Do not duplicate these cases at helper boundaries, assert private call counts or
source shape, derive expected costs with the producer, or add timing thresholds.
Assess any genuinely uncovered contract at the reconciliation owner before
adding a future case.

Support a future separation only if a concrete diff makes collector expectations
and metric rejection rules easier to review while preserving the table and
independent valid/invalid outcomes. Reject it if independence, sampling,
arithmetic, adequacy, privacy, stack accounting or exact ranking changes, useful
coverage must be weakened, or indirection outweighs clarity. Ordinary native
quality owns executable validation; passing tests alone cannot establish
reviewability.

## Delivery and remaining decision

This delivery adds only this evaluation proposal. Acceptance of the document
leaves the runtime decision open. No extraction, new dependency/public API,
receipt-publication consolidation, fact activation or unrelated maintenance is
included. No accepted architecture decision, new prevention rule, custom proof
script or architecture-model change is needed. The ownership table expresses
the proposed boundary without an additional diagram.

No task-specific Faktorial Runtime Notes or additional compliance context was
supplied. Existing independent evidence validation, privacy and retention rules
remain constraints. Ordinary native `run-quality` targeting review owns Windows
`make.cmd quality`, including lint, full repository tests and applicable Consul
preparation. No local lint, test, typecheck, quality, capture or performance result
is claimed; native acceptance remains pending.
