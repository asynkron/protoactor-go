# Sanitized analysis of linked actor profiles

Use the [capture commands and retention policy](actor-profiles.md) to obtain the
original manifest and artifact from a **successfully exited** capture process.
Run the read-only analyzer from the repository root:

```powershell
go run -mod=readonly ./cmd/profile-summary -manifest="$profileDirectory/ping-cpu.json" -profile="$profileDirectory/ping-cpu.pprof"
go run -mod=readonly ./cmd/profile-summary -manifest="$profileDirectory/ping-memory.json" -profile="$profileDirectory/ping-memory.pprof"
go run -mod=readonly ./cmd/profile-summary -manifest="$profileDirectory/spawn-cpu.json" -profile="$profileDirectory/spawn-cpu.pprof"
go run -mod=readonly ./cmd/profile-summary -manifest="$profileDirectory/spawn-memory.json" -profile="$profileDirectory/spawn-memory.pprof"
```

Analysis does not run a workload, install a collector, mutate the inputs, require
the analysis checkout to match the measured revision, or replace `manifest.profile`.
The Go interface is `benchmark.SummarizeProfile(artifactPath, manifest)`. Both
interfaces return [profile-summary.v1.schema.json](profile-summary.v1.schema.json).
The command emits one JSON object on stdout, exits zero only for `valid`, exits
one for invalid/insufficient evidence or an output failure, and exits two for
invalid arguments. Diagnostics use fixed vocabulary, omitting input values and
raw file/parser errors. Capture exit receipts remain required: a manifest is an
attestation, not a signature or proof that its process exited zero. Legacy
captures without linked manifests cannot establish this provenance; never
manufacture run identity, sampling history or scope to analyze them here.

## Linkage and sample interpretation

Before publishing costs, analysis checks manifest/artifact schema versions,
profiling mode, successful workload and iteration status, completed work, matching
run/revision identity, finalized capture status, artifact SHA-256 and byte count.
It also accepts preset CLI manifests containing a `valid` analyzed summary,
checks their recorded period, and recomputes costs from the artifact rather than
trusting the existing metrics. Neither input form is mutated.
It accepts the existing capture contract's exact scope and sampling vocabulary,
including the recorded heap point. It checks the parsed period against 100 Hz
CPU (10000000 ns), the recorded memory sampling rate, or block rate 1. The source
revision is the **measured manifest revision**, never the analyzer's revision.
SHA-256 and byte count describe the original encoded bytes, before decompression.
Encoded and decoded profiles are independently limited to 64 MiB; the command
also limits manifest JSON to 1 MiB. Only native protobuf pprof inputs (gzip or
uncompressed) are accepted.

Each metric has its own sample type, unit, total, positive stack-record count
and up to ten function costs:

| Kind | Types and units |
| --- | --- |
| CPU | `samples/count`, `cpu/nanoseconds` |
| Memory | `alloc_objects/count`, `alloc_space/bytes`, `inuse_objects/count`, `inuse_space/bytes` |
| Block | `contentions/count`, `delay/nanoseconds` |

Heap values are pprof's scaled estimates. Allocation is process cumulative and
live heap is the documented GC snapshot; neither is a measured-phase delta.
Keep metrics separate; do not add them across sample types.

Flat cost belongs to the innermost leaf, including inline frames. Cumulative cost
counts a function once per stack record, even through recursion. Unsymbolized
frames retain `[unknown]` costs; excluded names aggregate under `[other]`.
Names are limited to symbol-like strings in selected repository, main, runtime
and standard-library namespaces. Paths, labels, mappings, filenames, comments,
addresses and machine metadata are never copied. Other dependencies and unsupported
symbol spellings lose their names but retain their costs. Costs sort by cumulative
value, then flat value, then name. Top-ten totals need not equal the full metric
total, and cumulative costs overlap between callers and callees.

## Adequacy and failure statuses

`valid` means linked, well-formed data meeting conservative reporting floors:
at least 20 CPU samples with time consistent with the sampling period; at least
ten positive stack records for **each allocation metric**; and at least one
positive record and positive total for every other metric. Heap records are
aggregated by stack, not independent allocation events. These floors are not
confidence intervals or proof of a statistically representative hotspot. A
zero live-heap metric suppresses the complete summary as insufficient rather
than claiming a successful zero cost. Increase work consistently with matching
baselines and inspect samples when these floors are not met; do not infer a
speedup from profiling output.

Every other status omits `metrics`:

| Status | Meaning |
| --- | --- |
| `invalid_manifest` | Missing/malformed manifest, inconsistent identity, completion, scope or collector metadata |
| `workload_failed`, `capture_failed`, `output_failed` | Run or capture/output failed; no successful evidence |
| `artifact_mismatch` | Nonempty bytes differ from the manifest digest or byte count |
| `sampling_mismatch` | Parsed period differs from the recorded collector settings |
| `missing`, `unavailable` | File absent, unreadable, nonregular, or input exceeds a size bound |
| `corrupt` | Invalid protobuf/gzip, sample types/units, negative or overflowing costs, or inconsistent CPU sample/time values |
| `empty` | Empty file or no sample records |
| `undersampled` | Positive data below a reporting floor, including a zero metric |
| `unsupported` | Unknown capture kind |

Identity/scope fields may be absent when metadata cannot safely establish them.
For `artifact_mismatch`, any emitted digest/size describe the observed artifact,
not an accepted link. No invalid result is a zero-cost measurement. Share only
sanitized JSON; keep raw files, manifests and unsanitized pprof diagnostics private
under the linked capture retention/cleanup policy.

Deterministic summary fixtures independently encode CPU totals and
inline/recursive flat/cumulative costs, separate allocation/live-heap costs,
unknown frames, privacy, invalid inputs, linkage, sampling and size limits.
Existing capture/workload coverage owns finalization, accounting and cleanup.
Native `make.cmd quality` owns execution, including the base branch's real-profile
evidence adapter described in the linked capture guide. This analysis capability
alone makes no real-profile hotspot, current-candidate acceptance or speedup claim.
