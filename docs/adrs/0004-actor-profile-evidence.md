# ADR 0004: Actor profile evidence

Status: Accepted

## Context

The actor workloads already share the versioned runner and clean source
attestation from ADR 0003. CPU, allocation and live-heap evidence need explicit
capture scope, independent validity and safe output for downstream publication.
Iteration callbacks own setup and joined teardown outside their timed interval.

## Decision

Keep baseline collection disabled. Select at most one standard runtime/pprof
collector per fresh process with the examples' existing CPU, memory and block
flags. Wrap the shared runner rather than altering actor behavior or its timing
boundaries. CPU/block scope includes warm-up, setup, work, cleanup and runner
overhead. Heap captures process-lifetime allocations and live heap after joined
cleanup and a forced GC. Keep the process memory sampling rate unchanged.

Extend manifest v1 with an optional versioned profile summary. The already
checksummed google/pprof profile package decodes the native format; no custom
protobuf parser or profiler framework is introduced. Record run/revision,
mode, sampling settings, actual period and artifact SHA-256. Summarize separate
sample types with totals and flat/cumulative costs, deduplicating recursion.
Allow only known function namespaces and symbol characters in public evidence.
Do not copy raw metadata, mappings, filenames, labels or command diagnostics.

Missing, invalid, empty, insufficient or unfinalized captures fail the profiling
run. Invalid reports omit costs rather than asserting zero. CPU requires at
least 20 sampled ticks; each allocation type requires 10 positive stack records;
live heap and block types require a positive record. These are exploratory
capture floors, not confidence intervals or performance assertions.

Canonical quality owns real captures of both workloads with matching baseline
inputs, independent totals/cost reconciliation and filtered pprof top tables.
It reuses the clean disposable clone, retains only sanitized JSON/log evidence
and removes raw profiles and binaries even on failure. Deterministic owner
tests protect arithmetic, sample separation, invalid states and privacy.

## Consequences

Existing baseline readers keep their fields and semantics. Legacy CPU/block/
heap flags remain usable; preset profile runs use stricter private output and
validity checks. Profiled elapsed times are not baseline speed measurements.
Process-lifetime heap costs cannot be interpreted as measured-phase deltas;
post-cleanup live heap does not estimate peak working set. Unrecognized function
names aggregate into `[other]`, sacrificing detail to preserve safe evidence.
Scheduled retention/publication policy belongs to downstream work.
