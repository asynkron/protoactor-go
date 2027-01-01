---
title: "Baseline and profile writers could share code for JSON files and receipts"
summary: "Both writers save JSON and record the filename, SHA-256 hash, byte count and full evidence in a receipt. Changes to that format need review in two places. The proposal would evaluate a shared helper while keeping each writer’s error reporting and cleanup rules separate."
component: "Test reports"
---

# Baseline and profile writers could share code for JSON files and receipts

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `internal/quality`, baseline and profile evidence publication.
Task: fk397, Architecture Proposals, 2026-12-26.

## Evidence and scope

Build rechecked owning source at
`ef9d787984a0cf99320fb476f98a7ff9c8fd290d`, the same revision inspected by
Investigation. No later checkout change superseded the concern.
[runBaselines publication](https://github.com/asynkron/protoactor-go/blob/ef9d787984a0cf99320fb476f98a7ff9c8fd290d/internal/quality/baselines.go#L181-L222)
and
[writeProfileEvidence and transport](https://github.com/asynkron/protoactor-go/blob/ef9d787984a0cf99320fb476f98a7ff9c8fd290d/internal/quality/profiles.go#L155-L226)
independently marshal typed evidence, append a newline, write a generated JSON
artifact, compute its SHA-256 and byte count, and construct a receipt containing
`file`, `sha256`, `bytes` and the complete `evidence`. Both already use
`writeCompressedEvidence`; compression is not a missing shared mechanism.
Their error reporting and failed-file cleanup differ.

The closed evidence-only Project Health review fk367 nominated this concern at
`b90c5054808d6b6cd522e6a22611915d09cddd3d`. Its live duplicate scan identified
the receipt construction in both writers; direct Build source reads confirm
the shared behavior at the revision above. The maintenance concern is that
future changes to the common artifact/receipt contract need review in two
places. No current runtime defect, accepted extraction decision or performance
benefit has been proved. Health complexity measurements were partial, with
Go 1.25/1.26 source-processing and `examples/Makefile` parser warnings; they are
prioritization context, not evidence that consolidation improves this boundary.

Build checked the six existing architecture proposals: actor receive metrics,
cluster lookup/retries, Kubernetes pod mapping, OpenTracing receive spans,
quality package completion and remote decoding/dispatch. None owns artifact
receipt publication. In particular,
[quality package completion](quality-package-completion-ownership.md) concerns
test event collection rather than these workload artifacts. Investigation's
bounded task search found 25 closed profile records, one unrelated open
feature-documentation task and no open receipt result. This is a dated bounded
check, not an exhaustive claim about future work. Build refreshed fk367 and
fk222: both are closed. fk367 supplies review evidence; fk222 delivered native
profile integration and existing acceptance behavior. Neither is a pending
dependency or authorization for consolidation.

Existing decisions remain authoritative:

- [ADR 0003](../../../adrs/0003-versioned-actor-baseline-manifests.md) owns
  versioned workload manifests, source attestation and clean candidate execution.
- [ADR 0004](../../../adrs/0004-actor-profile-evidence.md) owns profile validity,
  sample semantics, sanitized output and private artifact cleanup.
- [ADR 0006](../../../adrs/0006-linked-actor-profile-captures.md) owns linked
  captures, independent reconciliation and complete compressed receipt retention.
- [ADR 0007](../../../adrs/0007-benchmark-fact-staging.md) concerns separate
  benchmark staging and pending native fact activation. A retained quality-log
  receipt does not attest fact ingestion, checkpoints or publication lineage.

## Proposed direction and alternative

Evaluate the smallest package-private shared mechanism for JSON artifact and
receipt publication, using existing code, types and the standard library.
Keep evidence collection, validation, reconciliation and execution ordering in
their existing callers. Keep caller error/cleanup policy explicit rather than
silently choosing one writer's policy for both. The helper signature and any
internal representation remain undecided until a concrete diff demonstrates
clearer ownership. Reuse the existing compressed transport without adding a
receipt schema, dependency or publication framework.

Retaining the two explicit writers is a valid alternative: typed payloads and
their failure policies remain locally visible. Reject consolidation if preserving
those differences requires a generic framework, duplicates transport, obscures
evidence ownership or merely moves similar lines behind indirection. Fewer lines
or a lower complexity score alone would not support the change.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Payload and identity | Keep `[]smokeEvidence` and `[]profileEvidence` complete, with unchanged field meanings. Hash and count the exact saved JSON bytes including the trailing newline. The receipt payload must reconstruct that artifact, rather than a reduced summary. |
| Files and privacy | Keep generated `actor-baselines-*.json` and `actor-profiles-*.json` filenames and safe basenames in receipts. Preserve private directory handling; publish no absolute paths, raw profiles, binaries or identifying diagnostics. Publication must not become a substitute for payload sanitization. |
| Caller policy | Baseline publication returns underlying errors, joins encoding/write errors with close errors and does not remove failed files here. Profile publication uses sanitized artifact errors and attempts removal on encoding/write/close failure; it retains the artifact after receipt/transport failure. Do not silently normalize these policies. |
| Transport | Keep `Baseline smoke` and `Profile acceptance` labels, complete gzip receipts, ordered numbered base64 parts of at most 2048 compressed bytes and the 24 KiB formatted transport budget. Reject overflow before output; do not drop fields to fit. |
| Output failure | Compression, failed output and short output remain errors. An output writer may already have consumed bytes when it fails; never claim transactional rollback or successful complete retention in that case. |
| Execution and acceptance | Baseline publication must succeed before `runProfiles` proceeds. Keep independent profile reconciliation and all existing capture validity, source, sample, retention and joined-cleanup requirements outside any shared publication mechanism. |

## Evaluation that can support or reject sharing

Reuse the existing owner-boundary coverage in
[profiles_test.go](../../../../internal/quality/profiles_test.go):

- `TestProfileEvidenceRetainsCompletePayloadAndFileIdentity` reconstructs ordered
  multipart output, decodes gzip/JSON, reads the identified saved artifact and
  independently recomputes its digest and byte count. It checks retained capture
  identity, costs and acceptance fields, safe filename/privacy and failed output.
- `TestProfileEvidenceRejectsOversizedTransportWithoutPartialOutput` uses a
  deterministic high-entropy payload to require overflow rejection with no
  partial output. This protects a real retention budget rather than timing or
  implementation shape.

For a future candidate, require both callers' reconstructed receipts to retain
the complete independently expected evidence and match saved artifact bytes,
including the newline, digest and length. Preserve explicit errors on failed or
short output and no emitted parts on overflow. Assess existing baseline coverage
before extending only a genuinely uncovered baseline policy at its publication
owner. Do not duplicate the profile suite, assert private helper calls or source
shape, or introduce timing thresholds. No tests are added or changed for this
documentation delivery, and the cited cases are coverage observations rather
than new passing results.

Support sharing only when a concrete diff makes the common publication contract
easier to review while preserving the table and these independent observations.
Reject it for changed byte identity, incomplete payloads, privacy leaks, altered
failure/cleanup policy, reordered execution, weakened tests or a framework whose
indirection outweighs clarity. Passing tests alone cannot prove maintainability.

## Delivery and remaining decision

This delivery adds only this evaluation proposal. It authorizes no runtime
extraction, profiling/actor change, schema change, native fact activation or
accepted architecture decision. No ADR reservation, new rule, custom proof or
architecture-model update is needed. The proposal's boundaries are expressed
above without an additional diagram. No task-specific Faktorial Runtime Notes
or additional compliance requirements were supplied; existing evidence privacy
and retention contracts remain constraints.

Acceptance of the document leaves a future implementation decision open.
Ordinary native `run-quality` targeting review owns Windows `make.cmd quality`,
including repository lint, full tests and applicable Consul preparation. No
local lint, test, typecheck, quality or performance result is claimed here;
native acceptance remains pending.
