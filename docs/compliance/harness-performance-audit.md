# Test, benchmark and example harness performance audit

Task: fk63, labels `compliance`, `go`. Parent: fk50. Requirement source:
installed template fk49, **Performance**, `manual/fk49`:

> Proto.Actor is heavily performance critical.
>
> Any change to the core parts of the framework, needs proper investigation regarding all relevant aspects. CPU usage, Memory usage.
>
> Core modules should never introduce performance degradations.

## Scope and evidence

The assigned scope is `testkit/`, `cluster/cluster_test_tool/`,
`internal/quality/`, `examples/` excluding generated `*_grain.pb.go`,
`Makefile`, `make.cmd`, `buildall.sh`, `modtidy.sh`, `go.mod`, `go.sum` and
`docker-compose.yml`. Runtime implementations belonging to other fk50 audit
owners are context only. No generated grain file or framework runtime is edited.

This is a source-backed audit and repair, not a CPU/allocation measurement.
Expected evidence is an inventory of reusable workloads, costs, resource and
service isolation, actual command selection, meaningful behavior coverage and
explicit gaps. No tests, lint, quality, benchmarks, profiles or example main
programs ran in the Build agent. Native verification supplies execution evidence
after commit. No task-declared static proof script is required.

Directly inspected files:

- `testkit/await.go`, `await_test.go`, `testprobe.go`, `testprobe_test.go`,
  `testmailboxstats.go`, `testmailboxstats_test.go`, `cluster_helpers.go`,
  `cluster_helpers_test.go`.
- `cluster/cluster_test_tool/cluster_fixture.go`, `in_memory_cluster_fixture.go`,
  `wait_helper.go`, `pubsub_cluster_fixture.go`; scoped searches of the fixture
  tests identified polling and timeout scenarios. New fixture/wait tests were
  reviewed with their owning helpers.
- `examples/actor-inprocess-benchmark/main.go`,
  `examples/actor-spawn-benchmark/main.go`,
  `examples/remote-benchmark/node1/main.go`, `node2/main.go`, and all three
  modules' `go.mod` files; their new regression tests; remote benchmark Makefile.
- `examples/actor-opentelemetry/main.go`, `actor-jaegertracing/main.go`,
  `opentelemetry/main.go`, `opentelemetry-custom-provider/main.go`,
  `cluster-node-failure-opentelemetry/main.go`,
  `cluster-metrics/server/main.go` for owned instrumentation and workload context.
- `internal/quality/main.go`, `main_test.go`, the root build/module/service
  files listed above. Filename discovery and scoped text inspection covered all
  46 example module declarations; all declare Go 1.26.0 and replace this
  framework with the root checkout. Dependency sums were not regenerated, and
  dependency implementation internals were not audited.

Context-only runtime inspection confirmed ActorSystem.Shutdown signals a
channel rather than stopping every root actor; Cluster.Shutdown has no context
parameter; the current gossip consensus query reads protected state without
waiting for convergence. Benchmark declaration searches identified existing
workloads below. This is not exhaustive line-by-line review of every example,
dependency, protocol or generated file.

## Confirmed defects and repairs

| Source boundary | Observation | Delivered behavior |
| --- | --- | --- |
| Remote benchmark node1 | Sender goroutine shared an ordinary `run` boolean with main, could still use the transport during shutdown, ignored handshake errors and logged every 50,000 pongs inside timed work. | Ctrl+C cancels a synchronous context-owned loop. Each iteration stops and waits for its local and remote actors before transport shutdown. Spawn/handshake errors are returned; spawn and handshake each have a five-second timeout. Incomplete/cancelled workloads return no duration and no throughput report. Only completed pair counts are reported, outside the timer. |
| Remote benchmark node2 | An extra root echo actor was never used by remote activation. | Removed the unused actor; registered kind and remote protocol stay unchanged. Transport shutdown and system signaling are deferred. |
| Spawn benchmark | Recursive actors were root-spawned, leaving over a million actors outside the iteration root's ownership. Ten systems were created without explicit teardown; request errors were ignored before a type assertion. | Children are context-spawned. Each iteration joins root/tree stop, then signals its system before the next iteration. Request/type/cleanup errors are returned. The sum workload and measured interval from spawn through reply remain; cleanup is outside that interval. |
| In-process benchmark | A zero workload never signaled completion; non-multiple batches could pass below zero and never finish. Throughput used float32 and an intermediate int product. | Last batches are capped by remaining messages, including explicit empty completion. Tests count real echoes. Throughput uses floating-point multiplication and seconds. Default million-message, batch-100 workload remains unchanged. |
| Profile ownership in all three benchmarks | CPU profile setup errors were ignored; some profile files were never closed. Block-profile write failures were ignored. Fatal exits inside setup could bypass earlier cleanup. | Setup/work runs in a returning function; main exits only afterward. CPU profiling stops before its file closes. Block profiling is disabled before writing and closing its file. Setup/write/close errors are returned. Heap-profile errors are also returned. |
| Cluster fixture | Removal shifted member pointers without clearing the tail; shutdown resliced without clearing references. Timeout wrappers detached inner operations from their waiter. | `slices.Delete` clears the removed tail; shutdown clears live entries before reuse. Consensus queries and parallel graceful shutdown are joined directly. Since runtime shutdown cannot be cancelled, the test runner bounds a hang; no synthetic timeout returns while work continues. Membership order and graceful flag are preserved. |
| Fixture WaitUntil | After reporting timeout, the one-shot channel was exhausted and polling could continue indefinitely. | Timeout reports and returns. Timer/ticker resources are stopped, and successful conditions return immediately. |
| Module/generation scripts | Unquoted command-substituted paths broke on whitespace; failed subshells could be followed by more work. `go get ./...` could change dependencies before tidying. | Bash scripts use quoted NUL-delimited paths, fail on module/generator command errors and exclude Git/runtime/vendor directories. Build reuses the tidy script. Tidy resolves the existing modules without a preceding dependency upgrade. These modifying scripts are not quality checks and were not executed here. |

The new base `ff8452ccaafb60ac4bee73f3616901a1561bf58b` already contains
`make.cmd`, `make quality` and `internal/quality`. Investigation's missing-harness
finding referred to older fd022e45 and is superseded; those entrypoints were
reused. The remaining coverage repair explicitly selects the three changed
benchmark modules in the same native gate. Empty or incomplete later-module
streams cannot borrow earlier test counts to appear complete.

## CPU, memory and workload realism

| Surface | Source-observed work and retained resources | Interpretation and limits |
| --- | --- | --- |
| TestProbe | A 100-entry channel retains messages and sender PIDs; filtering drains messages and creates timeout timers. A full channel blocks actor reception. The probe retains context and last sender. | Suitable for bounded behavior scenarios with an active consumer, not an unconstrained load sink. Message, sender, filtering and timeout semantics remain unchanged. CPU, allocation and blocked-receiver magnitudes are unmeasured. |
| Await and mailbox stats | Await evaluates conditions periodically and creates timers. Stats lock and append to three histories; middleware records messages before forwarding. | Polling cost depends on predicate and duration. Histories deliberately retain payload references for assertions and are not bounded production telemetry. Exposed histories require synchronization or quiescence when read. No speculative pooling or truncation policy was introduced. |
| Cluster fixtures | Actor systems, transports, gossip/provider work and membership slices are owned per fixture. In-memory fixtures share one provider agent and use ephemeral remote ports. | Cleared references remove an identified retention path. Parallel shutdown no longer doubles goroutines with timeout wrappers. Runtime graceful shutdown still has its own delay and cancellation limitations; the fixture does not establish a global leak-free guarantee. |
| In-process benchmark | Two actors per client, two clients per CPU, bounded mailboxes, batches of 100, a request message reused within a batch and a new reply per ping. Seven dispatcher throughputs are exercised. | The throughput timer excludes actor creation and stop, explicit GC and two-second inter-run pauses. CPU/block profiles encompass all of those phases and profiling itself. This measures small pointer-message ping/pong dispatch, not application handlers, serialization or network cost. Client count and host scheduler affect results. |
| Spawn benchmark | A recursive fanout of ten partitions one million integers; every tree node owns actor state, mailbox, PID and replies. Each run creates a system. | The timer includes tree creation and replies, excludes tree teardown/system signal. Hierarchical ownership adds real parent-child bookkeeping compared with the formerly leaking root-spawn workload; historical numbers are not directly interchangeable. CPU profiles include setup/cleanup across ten iterations. The final heap profile is not a forced-GC live-retention measurement. No speed or heap-size claim is made. |
| Remote benchmark | Loopback gRPC/protobuf echo, an immutable reused Ping and a fresh Pong per message; local and remote bounded million-entry mailboxes can retain substantial pending work. | The timer covers sending through all expected replies, excluding activation/handshake/cleanup and result logging. CPU/block profiles include those phases and transport activity. A two-minute workload deadline is a failure/hang bound, not a speed assertion. Empty payloads and loopback are not representative of WAN latency, partitions, mixed payloads or backpressure. |
| Quality harness | Sequential module subprocesses; streaming JSON decoding, observations per test and the last 64 KiB of output per active package. Child `go test` still parallelizes packages. | Work and evidence retention scale with selected tests. New modules add real test/compile/vet cost, not per-message framework overhead. No new daemon, dynamic plugin or parallel runner was introduced. |

The no-core-degradation requirement is explicitly assessed: no framework runtime
algorithm is changed. Harness reference clearing and joined cleanup remove
identified retention paths; they do not prove CPU/allocation equivalence or
global performance safety. Additional cancellation checks, parent-child
bookkeeping and tests have costs. Numerical throughput, memory and race/leak
claims remain unknown until appropriate runtime evidence exists.

## Reusable benchmarks and actual command coverage

Declaration inventory identifies actor context message processing with/without
middleware and spawn middleware variants (`actor/actor_context_test.go`),
request/reply (`actor/future_test.go`), PIDSet add/remove/clear/reuse
(`actor/pidset_test.go`), registry ID conversion
(`actor/process_registry_test.go`), rendezvous selection
(`cluster/rendezvous_test.go`), eventstream publish
(`eventstream/eventstream_test.go`) and MPSC workloads
(`internal/queue/mpsc/mpsc_test.go`).
`examples/cluster-restartgracefully/client/main_test.go` also declares a nested
client benchmark; it is not selected by root patterns. These are inventory
leads, not executed or independently validated performance measurements. Reuse
the owning workload when relevant instead of duplicating a microbenchmark here.

| Entrypoint | Delivered selection | Explicit gaps |
| --- | --- | --- |
| `make quality` / Windows `.\make.cmd quality` | Existing Go runner executes `go -C <module> test -mod=readonly -json -short -vet=all -timeout=60s ./...` sequentially for root, actor-inprocess-benchmark, actor-spawn-benchmark and remote-benchmark. Aggregated test observations retain package identities and incomplete-stream failures. | Short-mode skips remain skips. This is not full non-short testing, revive lint, race testing, benchmark measurement, all-example execution or coverage of all 46 nested modules. |
| Legacy `test`, `test-short`, `test-race`, `vet`, `lint`, `bench` | `PACKAGES` is root `go list ./...` filtered to exclude `/examples/`, `/persistence`, `/scheduler`. Short/race targets add their respective flag. Lint installs revive at `latest`; bench does not suppress ordinary tests. | Persistence/scheduler exclusions differ from canonical quality. Revive is not run by quality; its unpinned installation and style diagnostics are a separate legacy limitation. |
| Legacy `benchmark` | Root packages excluding paths containing `/log`, with `-benchmem`, `-run=^$`, and the selected Benchmark prefix. | Does not cross nested module boundaries; differs from PACKAGES. No isolated service setup, baseline comparison or meaningful threshold is implied. |
| `build`, `proto`, worktree setup | Root `go build ./...`; Bash tidy/protocol generation; root `go mod download` in the assigned worktree. Windows wrapper dispatches quality/worktree natively and other targets to make.exe. | Download is not compilation or test evidence. Generation needs Bash, protoc and the plugins used by each build.sh and intentionally modifies generated/module files. |

There are 46 nested example modules, of which 43 remain outside canonical
quality. Non-module example files remain governed by root discovery and legacy
filters. All-example execution is unsuitable as an acceptance shortcut: many
examples wait for console input, bind fixed ports or need multiple processes.
The remote benchmark's tmux Makefile is an interactive convenience with fixed
session `eg`, not isolation for automated verification. Node1 now stops with
Ctrl+C; node2 retains its Enter-to-exit behavior. Manual runs use ports 8081 and
12000; regression tests use two transports with ephemeral loopback ports.

Consul-dependent tests require a local agent on 8500; the provider integration
test skips in short mode. Repository instructions name Consul dev 1.21.4 while
compose declares the older `consul:1.10`. Compose also supplies etcd v3.5.0 on
2379/2380 and ZooKeeper 3.7 on host port 8000, with fixed container names and
restart policies. These shared names/ports do not isolate concurrent test runs.
OTLP examples expect a collector on 4317; Prometheus examples bind 2222;
persistence/Kubernetes examples need their own backends or cluster. No service
availability, image compatibility or non-short service result was established
here. No service was started merely to claim audit coverage.

## Instrumentation and test-value decisions

Testkit/fixture helpers and the three benchmarks create no new spans or metric
instruments. Completed pairs, elapsed time and messages/second are useful,
documented workload output. Per-50,000-pong logging was removed from timed work.
Fixture lifecycle/error logs remain useful outside throughput measurements.
No additional per-message telemetry or vanity metric was added.

The inspected OTel/Jaeger examples are demonstrations: actor tracing enables
middleware and exporter setup; Jaeger samples every trace and logs spans. Random
leaf sleeps dominate those examples' request time and logging/exporter work adds
CPU/allocations. Custom-provider metrics use a three-second stdout reader;
Prometheus examples expose a scrape port. Provider shutdown exists in the OTel
and custom-provider examples, but some shutdown errors are ignored and console
lifetimes and actor cleanup differ. The node-failure example creates a manual
span from a background context but does not pass its returned context to the
cluster request; its propagation comment is not proof of a shared trace.
Fixed join sleeps are demonstration assumptions, not deterministic failure or
recovery evidence. Those examples must not be used as performance baselines or
propagation acceptance tests. The cross-cutting definitions, propagation,
cardinality and enabled/disabled instrumentation assessment remain with fk61
through fk50; no neighboring instrumentation runtime was edited.

Behavior coverage authored for native quality:

- In-process tests send actual actor messages and independently count echoes for
  zero, partial, exact and multiple batches. Deadlines only bound a hang.
- Spawn tests check independently known sums across reused-system iterations
  and observe Started/Stopped notifications for every owned actor; no started
  actor may remain after iteration cleanup. Failure cleanup also stops observed
  survivors. They do not assert private tree shape or a machine-speed threshold.
- Remote tests use real two-system loopback transport. They verify complete
  pair counts and remote actor stop, cancel deterministically from the first
  received ping without returning a successful duration, and cover pre-cancelled
  work without starting a system. Network errors/partitions, profile I/O failure
  injection and large-workload resource magnitudes are not separately tested.
- Fixture tests exercise real in-memory cluster membership, removal, graceful
  shutdown and reference release through GetMembers' public borrowed storage.
  This protects reference ownership without private capacity or GC assertions.
  The timeout test uses an already-expired timer and captures the helper's error
  report; returning after that report is the liveness contract.
- Await's elapsed-time success predicate was replaced by explicit false/true
  condition progression; the existing real timeout contract stays. Mailbox stats
  uses its existing received-message signal and synchronized reads instead of
  sleeping 50 ms; it now stops its actor/system. Existing probe sender, typed
  message, filtering, no-message and cluster helper tests remain unchanged.
- Quality parser tests retain interleaved/subtest counts and malformed/build/
  incomplete stream rejection, and now reject an empty later module after a
  successful earlier stream. No source-string or private call-count test added.

The pubsub fixture's four-second sleeping subscriber intentionally exceeds its
configured two-second subscriber timeout. It models a timeout scenario rather
than a readiness guess and was left in place; pubsub behavior is owned by fk56.
No whole-repository test or naming cleanup was performed. In-scope names such as
`fixTure`, `tmpNode`, `remotePid`, `cpuprofile` and opaque throughput `x` were
removed or made idiomatic while preserving flags and public helper names.

A live scoped QuickDup scan covered 13 non-generated production Go files and
returned two families: profile setup across standalone benchmark modules and
existing typed-result extraction in TestProbe. Both remain intentionally local.
Sharing profile setup would add cross-module dependency plumbing; extracting
two small typed conversions does not improve the probe contract. The scan
excludes tests and is not a repository-wide duplication guarantee. Build reuses
the existing tidy script rather than duplicating its module traversal.

## Handoff and architecture

Native verification of candidate `784f5807` retained 445 passed, two failed
(the remote completion subtest and its parent) and four skipped test observations.
The exact run `0ea82b5e-6717-4236-961e-79917c1bf982-build-dnrrb89e2dsk-quality`
reported `future: timeout` during successful-workload cleanup and a missing
remote actor process. Source inspection confirms RootContext.StopFuture routes
Watch asynchronously through the endpoint watcher while Stop goes directly to
the writer; Stop can arrive before Watch. The benchmark now enqueues its native
Watch directly through the transport writer before sending Stop, then waits for
the termination future. This preserves existing wire messages and avoids the
competing enqueue paths without changing the framework runtime. The real
two-system completion/cancellation regression remains unchanged because it
protects actual cleanup; no sleeps, retries or deadline increases were added.
The repaired candidate still requires native verification. The general remote
watch-ordering limitation remains context for fk53, outside this harness repair.

No `Faktorial Runtime Notes` section was supplied; the Windows/native-verifier
ownership notes were applied. Agent-side hygiene consists of Go formatting and
`git diff --check`; tests, lint and quality remain verifier-owned. Request
ordinary `run-quality` targeting review after commit, without an invented
recipe or focused command. Full service/lint/race/remaining-module gaps above
must stay distinct from any passing short-test gate.

No C4 architecture-view update or ADR is needed: changes remain inside existing
example, fixture and quality components and keep deployment topology, public
Testkit behavior and remote wire schemas. Prevention guidance is committed in
`docs/rules/test-harness-ownership.md` and the existing pointer-container rule.
