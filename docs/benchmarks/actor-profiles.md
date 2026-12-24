# Actor CPU, allocation and live-heap profiles

Use the clean normal clone and Go/Git prerequisites in
[actor baselines](actor-baselines.md). Commit source first. A linked worktree
needs the documented disposable clone because Go VCS stamping requires a `.git`
directory. Both nested modules measure their local `../..` replacement and
check source identity before and after each run. Agents hand all execution to
Faktorial's native quality verifier.

## Repeatable commands

Create a private artifact directory **outside every checkout**. The following
PowerShell commands run separate bounded processes using exactly the same
resolved measure parameters within each workload. Set `GOWORK=off`, clear
`GOFLAGS`, and use the same hardware and Go toolchain. Each output file must be
new; the runner never overwrites an artifact. On Windows, restrict the directory
ACL to the verifier/operator account; Unix artifact files use mode 0600.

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
manifest. For larger captures, increase repeats in **all three matching runs**
within the documented bounds; never silently rerun until an assertion passes.

`-blockprof=<new-external-file>` still selects block profiling for ping, and is
also available for spawn presets. Use only one collector per process; combining profiling with `-instrumented` is rejected. Original
no-preset CPU/block (ping) and CPU/heap (spawn) usage remains available; those
legacy paths do not emit the new manifest/summary contract.

## Capture interpretation

Baseline mode keeps its existing timing/work accounting, with no profiler or
forced GC. CPU uses runtime/pprof's fixed 100 Hz sampler, started immediately
before the shared runner and stopped/joined on return. CPU and block include
warm-up, setup, measured work, joined teardown, actor system shutdown and runner
overhead between iterations. They are **not** restricted to the manifest's
summed `elapsed_ns` measured intervals. Block uses rate 1 ns.

Memory keeps the runtime's unchanged process sampling rate (normally 524288
bytes, recorded along with the actual pprof period). Changing MemProfileRate
after startup would misrepresent early allocations, so this runner does not
provide such a flag. After every iteration and all joined cleanup, it forces
GC and writes the heap before summary generation. `alloc_objects`/`alloc_space`
are **process-lifetime cumulative** estimated object counts/bytes, including
startup, source attestation, runner and warm-up. They are not measured-phase
deltas. `inuse_objects`/`inuse_space` are estimated live object counts/bytes at
that post-cleanup GC point. Go's memory profiler may lag by up to two GC cycles. They are not peak working set and may include
runtime caches or global pools. Sampled heap values are scaled estimates, not
an exact allocation census. Do not compare profiled elapsed time to baseline
as a speedup or add costs from allocation and live-heap types together.

## Capture and analysis boundaries

The capture owner first finalizes and hashes bytes using the
[profile-artifact.v1.schema.json](profile-artifact.v1.schema.json) contract.
Its `captured` status establishes finalization only, without claiming sample
adequacy. The preset CLI then independently analyzes those finalized bytes and
emits the linked sanitized summary below. Fact staging requires the summary's
`valid` status; a captured artifact alone cannot publish a healthy fact.
Capture and summary analysis live in separate source files so collector lifecycle
and sample interpretation retain distinct responsibilities.

The optional manifest file is written and closed before stdout is emitted.
An output failure marks stdout's manifest and profile as failed without exposing
private diagnostics. Require a zero exit and a successful manifest, rather than
accepting partial output.

## Linked sanitized summary

The optional `profile` in `protoactor.workload-run.v1` is described by
[profile-summary.v1.schema.json](profile-summary.v1.schema.json). It repeats the
manifest `run_id` and attested `git_sha`, records kind, scope, sampling settings,
actual period, raw-artifact SHA-256 and byte count. The digest safely identifies
the private artifact without publishing its path. Every sample type gets its
own units, exact sum of profile values, positive stack-record count and up to
ten functions sorted by cumulative cost, flat cost, then name. Flat cost belongs
to the leaf (including innermost inline frames); cumulative cost counts a
function once per sample even when recursive. Cumulative rows overlap and must
not be summed to estimate total cost. The bounded top list need not contain all
flat cost.

Only recognized source namespaces/symbol characters survive; others aggregate
as `[other]`. Missing symbols aggregate as `[unknown]`. Raw labels, function
filenames, addresses, mappings, binary names and parser diagnostics are omitted.
These are exploratory hotspots, not proof of a statistically significant ranking.

Missing files, corrupt encodings/sample types, empty captures, disabled sampling,
write/close failures and undersampling are explicit errors. A valid CPU capture
requires at least 20 sampled ticks and positive CPU cost. Allocation metrics each
require at least ten positive stack records; each live-heap and block metric
requires at least one. These are capture-adequacy floors, not confidence bounds
or performance thresholds. Invalid/insufficient summaries omit metrics, never
claim zero cost, fail the manifest and exit nonzero. A workload, cleanup or
source-identity failure also prevents successful profile evidence. Artifacts
above 64 MiB are unavailable to the bounded summarizer; decoded protobuf is
bounded to 64 MiB too.

## Inspection, verification and retention

For **private local inspection only**, use these views on each workload's files:

```powershell
go tool pprof -top -sample_index=cpu "$profileDirectory/ping-cpu.pprof"
go tool pprof -top -sample_index=alloc_space "$profileDirectory/ping-memory.pprof"
go tool pprof -top -sample_index=alloc_objects "$profileDirectory/ping-memory.pprof"
go tool pprof -top -sample_index=inuse_space "$profileDirectory/ping-memory.pprof"
go tool pprof -top -sample_index=inuse_objects "$profileDirectory/ping-memory.pprof"
```

Repeat with `spawn-cpu.pprof` and `spawn-memory.pprof`. Raw pprof output can
disclose local paths or machine data; never paste it into public facts. The
native quality runner builds each executable privately in its existing clean
candidate clone, runs the six matched commands above and block smoke captures,
checks manifest identity/work, recomputes artifact digests, every sample total,
positive record counts and each reported flat/cumulative cost independently
from decoded profile samples. It executes `go tool pprof -top` for every sample
type with explicit units and retains only numeric table columns plus sanitized
functions. The quality log shows the sanitized commands, manifests and top
tables. `actor-profiles-*.json` under `FAKTORIAL_QUALITY_EVIDENCE_DIR` (or a new
OS temporary directory when unset) retains the same evidence, including matching
baseline manifests. Deterministic owner tests exercise missing, corrupt, empty,
undersampled and invalid-cost cases and known arithmetic/recursion/inline costs.
Full lint, repository/service tests and both nested-module tests remain in that
same native gate. No candidate capture or hotspot ranking is asserted here;
the native run provides measured output for the actual committed revision.

Native quality removes private profiles and executables on both success and
failure. Manually captured raw profiles/binaries stay in the operator's private
directory only until inspection/reconciliation completes, then remove that
explicitly owned directory. Do not commit raw profiles, binaries, generated
manifests or evidence JSON. Retain sanitized evidence with the task's native
verification logs; downstream scheduled publication and longer retention policy
are separate work. There is no automatic upload of raw profiles.
