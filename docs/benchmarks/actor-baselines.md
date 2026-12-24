# Reproducible actor baselines

For opt-in correlated traces/logs and export-on/off commands, see
[actor telemetry](actor-telemetry.md). Instrumented timings stay separate from
these baselines.

Run these commands from a **clean Git checkout**. Both nested example modules
replace `github.com/asynkron/protoactor-go` with `../..`, so they measure this
checkout. Go and Git must be installed. No Consul or other service is needed
for these two standalone workloads.

Use a normal clone with a `.git` directory. The installed Go toolchain does
not stamp linked worktrees (whose `.git` is a file), even with `-buildvcs=true`.
For a linked worktree, first create a disposable normal clone at its exact HEAD:

```powershell
$candidate = git rev-parse HEAD
$baselineClone = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
git clone --no-hardlinks --no-checkout . $baselineClone
git -C $baselineClone checkout --detach $candidate
```

Run the commands below from that clone and remove the disposable clone when
finished. Commit source changes first; never measure a clone as evidence for
uncommitted source. Canonical quality manages this clone and its cleanup itself.

```powershell
go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=smoke
go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=smoke

go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=measure
go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=measure
```

These commands also work in a POSIX shell. Set `GOWORK=off` and clear `GOFLAGS`
when your environment supplies workspace or compiler overrides. The baseline
rejects instrumented executables. Use the same hardware, Go toolchain and flags
when comparing timings; fixed parameters do not remove scheduler or host load
variation. These are library workloads, not measurements of Faktorial's tooling
traces, remote transport or a deployed application.

Each command writes exactly one JSON manifest to stdout; actor diagnostics go
to stderr. To retain a file, add an absolute external path such as
`-output=C:/benchmark-results/ping.json` (create the directory first).
The file must be new and outside the checkout, including symlink resolution.
Alternatively redirect stdout to an external file. Keep all generated results
outside tracked source. Do not redirect into the checkout: the source identity
check will reject a newly dirty worktree.

| Parameter | Ping smoke | Ping measure | Spawn smoke | Spawn measure |
| --- | ---: | ---: | ---: | ---: |
| `-size` | 1003 round trips/client | 1000000 | 1000 leaves/tree | 100000 |
| `-parallelism` | 2 clients | 4 | 1 tree | 1 |
| `-throughput` | 300 | 300 | 300 | 300 |
| `-batch` | 100 | 100 | 0 (inapplicable) | 0 |
| `-mailbox` | 110 | 110 | 0 (tree mailboxes are unbounded) | 0 |
| `-divisor` | 0 (inapplicable) | 0 | 10 | 10 |
| `-gomaxprocs` | 2 | 2 | 2 | 2 |
| `-warmup` | 1 | 1 | 1 | 1 |
| `-repeats` | 2 | 5 | 2 | 5 |
| `-timeout` | 30s | 5m | 30s | 5m |

Flags override preset values, including an explicit `-warmup=0`. Supplying a
baseline option without `-preset` is an error. Unknown presets, positional
arguments and options for the wrong workload are rejected. No-argument usage
retains the original example and its profiling flags. Without a profiling flag
or `-instrumented`, a preset run installs no profiling or telemetry exporter.
Adding one profiling flag selects `mode: "profiling"`; see
[actor profiles](actor-profiles.md).

## Accounting and timing

Ping measures sending `Start` through receiving the last pong from every
client. Actor system creation, peer spawning and acknowledged `Started`
notifications happen before the measured interval. `size` is **round trips**
per client, each comprising two individual messages; control/lifecycle messages
are excluded. The final partial batch is included. Per smoke iteration there
are 2006 round trips and 4012 individual messages. Across two measured
iterations there are 4012 round trips and 8024 messages; warm-up adds no work
to those totals.

Spawn measures root spawning, descendant spawning and arithmetic reduction.
The actor system and response collector are setup. Each tree sums integers
`0` through `size-1`, checked against `size*(size-1)/2`. Its actor count is
`size + size/divisor + ... + 1`, including the root and leaves. Smoke expects
1111 actors, 1000 leaves and sum 499500 per iteration; measured totals are
2222 actors, 2000 leaves and sum 999000. Dispatcher throughput applies to
every tree actor. `parallelism` controls concurrent independent trees.

Both workloads stop and join every owned peer or tree before returning.
All stops begin before waiting on any stop future; descendant teardown is
joined through its root. The library's ten-second stop futures bound cleanup.
Teardown and system shutdown occur after the measured endpoint. Each warm-up
iteration uses the same workload and ownership rules, but lives in `warmup`
rather than `samples`. Each iteration uses a fresh actor system. There are no
automatic sleeps or GC calls between baseline iterations.

The deadline covers the whole run, including warm-up, setup and repeats.
Cancellation or timeout still initiates and joins cleanup, which can extend
the deadline by up to the stop-future budget. Interrupt (Ctrl+C) uses this
same cleanup path. An incomplete run, incorrect sum or cleanup failure emits
`status: "failed"` and exits nonzero. Invalid configuration or unverifiable
source identity exits before allocating the workload and emits no manifest.
On failure, completed counts include only fully acknowledged clients or trees;
they do not estimate partially executed work. Never use failed-run durations
as successful throughput measurements.

## Manifest v1

The shared Go contract is `examples/benchmark.Manifest`; the portable schema
is [workload-run.v1.schema.json](workload-run.v1.schema.json).
`schema_version` is `protoactor.workload-run.v1`. Profiling reuses the identity,
parameter, environment and work fields with optional versioned `profile`
artifact metadata or an analyzed profile summary. The commands on this page
emit `mode: "baseline"` without that field.

`run_id` is a fresh random 128-bit hex identifier. `environment` records the
measured Git SHA, runtime Go version, OS, architecture, CPU description,
logical CPU count and effective GOMAXPROCS. CPU model availability is explicit
on unsupported hosts; logical CPU count is always recorded. Executable VCS
metadata must identify the same clean Git revision as the actual local library
replacement. The checkout is checked again after the run. A stale executable,
dirty checkout, missing Git/VCS data or nonlocal dependency is rejected.
Race/coverage/sanitizer builds cannot report baseline mode.

All times are UTC RFC 3339 timestamps. The top-level start/end interval covers
the whole run, including warm-up and cleanup. `elapsed_ns` sums only measured
sample durations. Each sample has an index (warm-up first), its measured
start/end, elapsed nanoseconds, separate setup/teardown nanoseconds,
acknowledged work and status. Samples that fail during setup may have zero
measured timestamps/duration. Parameters always contain every resolved input,
including zeros for inapplicable workload settings. `timeout_ns` uses integer
nanoseconds. `unit` identifies the throughput denominator (`round_trips` or
`actors`); work counters retain both ping units and the checked spawn result.

Manifests omit hostnames, usernames, source paths and environment dumps.
Elapsed durations need not match between otherwise comparable runs. Success
requires every configured warm-up and measured iteration to complete exactly
its expected work, successful cleanup, and stable source identity.

## Resource ceilings and verification

Inputs are bounded before actor allocation: size 1..100000000, parallelism
1..128, GOMAXPROCS 1..256, dispatcher throughput 1..10000, warm-up 0..20,
repeats 1..100 and timeout greater than zero through 10m. Ping additionally
limits total round trips to 100 million per iteration, batch to 1..10000,
mailbox capacity to `batch+1`..65536, and client-count times mailbox capacity
to one million. There are two bounded queues per client. Spawn limits leaves
to one million per tree, divisor to 2..100 and total live workload actors to
200000 per iteration. Size must be an exact power of divisor; tree sums must
fit the platform's native `int`. Although individual tree mailboxes are
unbounded, the actor ceiling and fixed fan-out bound the finite workload.
Collector/actor-system overhead is additional to the workload actor count.

Faktorial's verifier owns `make quality` (`.\make.cmd quality` on Windows).
It runs lint, root checks and tests explicitly in both nested example modules,
then the exact smoke commands above **twice each** from a disposable normal
clone of the clean candidate's exact commit. The clone has independent Git
objects (no hardlinks), and is removed after execution, including failures.
It checks distinct run IDs, matching fixed inputs, revision identity, exact
per-iteration and total counts/sums and complete successful intervals. It
never asserts identical timings. Commands and sanitized manifests are printed
in the native quality log and saved as `actor-baselines-*.json` under
`FAKTORIAL_QUALITY_EVIDENCE_DIR`, or a new OS temporary directory when unset.
Those receipts are generated evidence and must not be committed.

Deterministic tests cover exact ping counts/partial batches, spawn sum/tree
reuse, unsafe configurations, deadline/cancellation, wrong/incomplete results
and joined failure cleanup. Active-work cancellation is triggered by receipt
of a ping or a tree leaf request, using explicit completion signals. Harness
deadlines only prevent hangs. No baseline acceptance run is claimed by this
document; native quality supplies candidate-specific results.
