# ADR 0006: Linked actor profile captures

Status: Accepted

## Context

The shared benchmark runner already owns bounded work, measured intervals,
joined cleanup and clean local revision attestation. CPU and heap collection
must preserve these guarantees and remain independently useful before hotspot
analysis. Retained fk177 work couples collector finalization to summary parsing;
the capture child of plan fk210 separates those delivery boundaries.

## Decision

Select at most one standard runtime/pprof collector per fresh process using the
examples' CPU, memory and block flags. Wrap the existing runner, preserving
baseline accounting and timing. Reject concurrent telemetry mode. CPU/block
include warm-up, setup, work, joined cleanup and runner/collector overhead;
memory retains process-lifetime allocation semantics and samples live heap
after joined cleanup and explicit forced GC, with the process sampling rate
unchanged. Baseline installs no collector and forces no GC.

Extend manifest v1 compatibly with optional versioned ProfileArtifact metadata:
run identity, actual attested revision, kind, scope, sampling settings and a
SHA-256/byte count of successfully finalized bytes. Stream the digest through
the output writer; retain errors because StopCPUProfile returns none. Write,
short-write or close failure must not become a successful artifact. Keep
workload/source failure distinct and propagate manifest output errors. Require
zero exit and successful manifest/artifact status together.

Keep capture finalization distinct from analysis validity and adequacy.
`captured` asserts only finalization; it never certifies positive samples, zero
cost or a hotspot. Later analysis can independently inspect existing artifacts
without recapturing. It must bind to the same digest, run and revision and
explicitly reject invalid or insufficient inputs before publishing costs.

## Consequences

No parser dependency, profiler framework or core actor change is needed for
captures. Existing baseline/instrumented readers keep their fields and modes.
Private exclusive output files remain outside checkouts; public metadata
contains no artifact paths, mappings, labels or raw command diagnostics.
Legacy profiling usage remains available. On Windows the owning account must
protect the private artifact directory ACL. Raw captures/binaries are retained
only for private inspection/diagnosis, then removed. Sanitized analysis is now
an independent read-only command/API accepting an artifact plus its original
manifest. It uses the already checksummed google/pprof parser, bounds encoded and
decoded bytes, verifies digest/size, identity, status, scope and sampling before
publishing separate sample-type costs. Unknown frames retain costs; public output
copies no metadata or raw diagnostics and restricts function names to source
namespaces and symbol syntax. Invalid or insufficient data omits all metrics.
Documented reporting floors do not imply statistical confidence or a speedup.
The capture artifact contract stays unchanged; analysis never guesses source
identity or edits capture status. Canonical quality owns real CPU/memory captures,
matched baselines and block smoke captures in its clean candidate clone. Its
independent reconciliation checks artifact digest/size, native sampling/types,
adequacy, exact totals and complete ranked costs. Known-cost fixtures and altered
evidence protect this acceptance boundary independently of the producer. Private
damaged copies exercise invalid analysis; only sanitized statuses, manifests,
pprof rows and per-type hotspot findings survive joined raw-artifact cleanup.
Failure and partial evidence never certify the complete gate. See the
[profile guide](../benchmarks/actor-profiles.md) for evidence fields and retention.

Canonical quality also emits the complete sanitized evidence array in a final
structured log record, with the saved file's generated basename, byte count and
SHA-256. A generic temporary-file success message does not let later stages
recover its content. This record reuses the existing retained quality output
without publishing paths or adding another acceptance runner. Failed output
retention fails acceptance; truncated or unavailable logs remain unknown.
The complete JSON receipt is gzip-compressed, then split into numbered base64
parts of at most 2048 compressed bytes. The entire formatted transport is capped
at 24 KiB before output so both native line limits and the 64 KiB retained-read
bound can accommodate it, including native prefixes and the final gate result.
Overflow fails acceptance without publishing partial parts or dropping fields.
Consumers require every part, decode in order, concatenate, decompress gzip and
check the reconstructed evidence against the saved JSON byte count and digest.
