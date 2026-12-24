# Linked actor profiles and sanitized summaries

Use the clean normal clone and Go/Git prerequisites in
[actor baselines](actor-baselines.md). Commit source first. A linked worktree
needs the documented disposable clone because Go VCS stamping requires a `.git`
directory. Both nested modules retain their local `../..` replacement and
check source identity before and after each run. Agents hand execution to
Faktorial's native quality verifier.

## Repeatable commands

Create a private artifact directory **outside every checkout**. These PowerShell
commands launch separate bounded processes with matching fixed parameters for
each workload. Use the same hardware and Go toolchain; set `GOWORK=off` and clear
`GOFLAGS`. Every output must be new: the runner never overwrites a file. On
Windows restrict the directory ACL to the verifier/operator account; Unix
artifact files use mode 0600. Nothing uploads raw artifacts automatically.

```powershell
$env:GOWORK = 'off'
$env:GOFLAGS = ''
$profileDirectory = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $profileDirectory | Out-Null

go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=measure -warmup=1 -repeats=5 -output="$profileDirectory/ping-baseline.json"
go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=measure -warmup=1 -repeats=5 -cpuprofile="$profileDirectory/ping-cpu.pprof" -output="$profileDirectory/ping-cpu.json"
go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=measure -warmup=1 -repeats=5 -memprofile="$profileDirectory/ping-memory.pprof" -output="$profileDirectory/ping-memory.json"

go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=measure -warmup=1 -repeats=5 -output="$profileDirectory/spawn-baseline.json"
go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=measure -warmup=1 -repeats=5 -cpuprofile="$profileDirectory/spawn-cpu.pprof" -output="$profileDirectory/spawn-cpu.json"
go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=measure -warmup=1 -repeats=5 -memprofile="$profileDirectory/spawn-memory.pprof" -output="$profileDirectory/spawn-memory.json"
```

Ping resolves to 1000000 round trips/client, four clients, batch 100, mailbox
110, dispatcher throughput 300, GOMAXPROCS 2. Spawn resolves to 100000 leaves,
one tree, divisor 10, throughput 300, GOMAXPROCS 2. Both have one warm-up, five
measured iterations and a five-minute workload deadline, followed by bounded
joined cleanup and collector finalization. Parameters are recorded in every
manifest. For larger captures increase repeats in **all three matching runs**
within the documented bounds. Adequacy must be assessed from samples, never
assumed from elapsed time or a successful capture.

`-blockprof=<new-external-file>` remains available for ping and also works for
spawn presets. Use one collector per fresh process; combinations and profiling
with `-instrumented` telemetry are rejected. Original no-preset CPU/block (ping)
and CPU/heap (spawn) usage remains available; those legacy paths do not emit
the linked artifact contract. Ping's new memory flag requires a preset, as does
spawn's new block flag.

## Scope and sampling

Baseline keeps its existing timing/work accounting, without a collector or
forced GC. CPU uses runtime/pprof's fixed 100 Hz sampler, started immediately
before the shared runner and stopped/joined on return. CPU and block include
warm-up, setup, measured work, joined teardown, actor system shutdown, runner
overhead between iterations and collector overhead. They are **not** restricted
to the summed `elapsed_ns` measured intervals. Block uses rate 1 ns. Allocation
and timing overhead from collection must not be interpreted as a speedup.

Memory keeps the runtime's unchanged process sampling rate (normally 524288
bytes, recorded as `memory_rate_bytes`). Changing MemProfileRate after startup
would misrepresent early allocations; this runner provides no such flag.
After all iterations and joined cleanup, it forces GC and writes the heap
before manifest encoding. `alloc_objects`/`alloc_space` represent
**process-lifetime cumulative** estimated object counts/bytes, including
startup, source attestation, runner and warm-up. They are not measured-phase
deltas. `inuse_objects`/`inuse_space` represent estimated live object counts/bytes
at the post-cleanup GC sampling point. Go's memory profiler may lag by up to two
GC cycles; this is the runtime's available heap snapshot, not an exact census
or peak working set. Runtime caches and global pools may remain. Keep allocation
and in-use sample types separate; do not add them together.

## Artifact linkage and failures

The capture owner first finalizes bytes using
[profile-artifact.v1.schema.json](profile-artifact.v1.schema.json). It repeats the
manifest `run_id` and the actual attested `environment.git_sha`, and records
kind, scope, sampling settings, SHA-256 and byte count. The digest identifies
the private artifact without publishing its path. Hashing follows successful
writes and is finalized only after the collector and output close successfully.
No filenames, mappings, labels or local paths enter this metadata.

`captured` means bytes were finalized, **not** that samples are valid or
sufficient for analysis. There are no costs or hotspot claims in this capture
contract. The preset CLI independently analyzes the finalized artifact against
its manifest and emits a [sanitized summary](profile-summary.v1.schema.json)
in `manifest.profile`. Missing, corrupt, empty-sample or undersampled inputs
fail that analysis and the CLI run. Fact staging requires `valid` analysis;
a captured artifact alone cannot publish a healthy fact. Never infer zero cost
or a speedup from missing samples. A zero-byte output or collector write/short
write/close failure produces `capture_failed` with no artifact digest. Workload,
cleanup or post-run source-identity failure marks a finalized artifact
`workload_failed` and fails the manifest. Its bytes may remain for private
diagnosis, but must not be treated as a successful workload capture.

Manifest file write/close failures return an error and emit failed status with
`output_failed` metadata on stdout where possible. Stdout errors also return
an error. Configuration, collector-start and initial source-attestation failures
return before execution. **Require a zero process exit, successful manifest and
`valid` summary together for preset CLI runs.** Capture-only manifests retain
the `captured` artifact contract. Partial files or a successful-looking manifest
from an output that later failed to close are not evidence of success. All
preset capture/manifest paths reject outputs inside the measured checkout,
including symlinked parents.

## Analyze existing artifacts

Use the independent [sanitized summary command](profile-summaries.md) with an
existing finalized artifact and its original successful run manifest, containing
either capture metadata or an analyzed summary. It verifies
linkage and sampling before emitting costs, reports invalid/insufficient captures
explicitly, and keeps allocation and live-heap metrics separate.

## Verification, retention and cleanup

Deterministic capture-boundary tests check finalized byte digests/run linkage,
sampling settings, workload/finalization/output failures and exclusive external
outputs. Existing runner and workload tests retain accounting, cancellation and
joined actor cleanup coverage. Canonical native `.\make.cmd quality` owns lint,
repository/service-backed tests and both nested-module tests. The repository's
native profile evidence adapter builds each executable privately in the owned
clean candidate clone, runs the matched baseline, CPU and memory commands above
with `-repeats=1` for native acceptance, and block smoke captures, then checks
manifest identity and completed work. Native acceptance keeps one warm-up and
the full measure workload size, using identical resolved parameters across the
three separate processes. This bounds repeated workload execution within the
full quality gate; it does not change the measure preset defaults or the
five-iteration commands above for manual profiling. Sample adequacy checks stay
unchanged: a short capture fails rather than weakening a floor or publishing
zero costs. Neither configuration promises statistical confidence or a speedup.
It independently recomputes artifact digests and byte counts, checks native
sample types/units and collector periods, and recomputes sample totals, positive
record counts and the complete ordered top-ten flat/cumulative costs from
decoded profiles. Unknown frames retain their costs; inline frames and recursion
follow the summary contract. Altered, omitted, duplicated or incorrectly ranked
cost rows cannot pass reconciliation. Deterministic adapter fixtures specify
their costs independently of the summary producer and exercise these mutations.
It runs
`go tool pprof -top` separately for every sample type with explicit units and
retains only numeric columns and sanitized functions. For every real CPU and
memory capture it analyzes private damaged copies: a missing file, corrupt
protobuf, truncated file, empty sample set and one-record undersampled profile.
The expected statuses are respectively `missing`, `corrupt`, `empty`, `empty`
and `undersampled`; each must omit costs. These are rejection exercises, never
new workload measurements. It also checks immutable fact staging for valid CPU
and memory summaries. No current-candidate adequacy,
hotspot ranking or acceptance result is asserted by this documentation.

For private inspection, use `go tool pprof -top -sample_index=cpu <cpu-artifact>`
and separate `alloc_space`, `alloc_objects`, `inuse_space`, `inuse_objects` views
of each memory artifact. Raw pprof output may disclose paths or machine data;
do not paste it into public facts. Native quality logs retain sanitized commands,
manifests and tables. `actor-profiles-*.json` under
`FAKTORIAL_QUALITY_EVIDENCE_DIR` (or a new OS temporary directory when unset)
retains the same evidence, including matching baseline manifests. Each profiled
entry includes `artifact_reconciled: true`, `invalid_captures` case/status and
`costs_omitted` receipts (CPU/memory), and `hotspot_findings` naming the leading
cumulative function for each sample type with its flat, cumulative and total
costs and units. Rankings inherit the documented adequacy limits and scope;
allocation and live-heap findings remain separate. The full summary is in
`manifest.profile`, linked by run ID, measured revision, digest and byte count.
The `command` and `pprof_top` fields retain commands with only private executable
and artifact paths replaced by placeholders. They are templates to replay in
the owned clone with new private paths, not executable paths to retained files.

Native quality prints accepted invalid-case receipts and findings as it
progresses; the JSON array is written after all captures succeed. On an earlier
failure, retained logs may therefore contain only partial evidence. No JSON or
successful subset certifies the complete gate. Capture failures retain only a
known status vocabulary, including `artifact_mismatch`, `sampling_mismatch`,
`invalid_manifest`, `output_failed` and `unsupported`; unknown/malformed output
becomes `unavailable`, with raw diagnostics withheld. Inspect the current
candidate's canonical quality result before using any findings. Native quality
removes private profiles, damaged copies and executables on both success and
failure, and a cleanup error fails the gate.

After saving the complete array, quality emits a JSON receipt with
`file` (generated basename only), `sha256` and
`bytes` identifying that exact saved file, and `evidence` containing the complete
array. This makes the sanitized manifests, pprof views, reconciliation and
invalid-case receipts available together in retained command output even when
the OS temporary fallback directory is no longer discoverable. Failure to write
this record fails acceptance. The digest covers the saved UTF-8 JSON bytes,
including their trailing newline; it is separate from each raw profile digest.
The complete receipt is gzip-compressed without omitting any fields, then
transported as `Profile acceptance evidence gzip part i/n: <base64>` lines.
Require every numbered part in order, base64-decode each payload, concatenate
the decoded bytes, decompress the gzip stream, then parse the receipt JSON.
Each part holds at most 2048 compressed bytes. The entire formatted transport
must fit within 24 KiB before any part is emitted; otherwise quality fails
with an explicit transport-budget error. This bounds both individual lines and
the total receipt, leaving room within the 64 KiB retained tail for native line
prefixes and the final quality result. No summary, view or receipt is dropped
to meet the budget. The saved JSON and its digest remain uncompressed.
After reconstruction, serialize `evidence` as compact Go JSON plus one newline
and require its byte count and SHA-256 to match `bytes` and `sha256`.
Missing parts, decompression errors or mismatched identity mean incomplete evidence.
Read these parts from the exact candidate's native quality log and retain its
sanitized payload in task evidence. A truncated or unavailable log remains
incomplete evidence; a filename/digest receipt alone cannot establish findings.

Keep raw profiles, binaries, generated manifests and run evidence outside Git
and public task facts. Retain private artifacts only until inspection or failure
diagnosis completes, then remove the explicitly owned artifact directory and
any manually built binaries. On Windows first inspect the resolved absolute
directory and ensure it is the one created above before using
`Remove-Item -LiteralPath $profileDirectory -Recurse`. Retain only sanitized
evidence in task logs. Scheduled publication and longer retention policy belong
to downstream work.
