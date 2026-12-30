# Canonical quality

The tracked `.faktorial/main-verify.json` grants the complete native gate a
30-minute command budget. This includes cold compilation, lint, service readiness,
all test phases and workload/profile acceptance, rather than only test execution.
In retained run `35e0f1e1-027c-4701-a2a3-8acb2f1ec205-build-dnu0xdv69gr4-quality`,
the root-module command completed with 1014 tests and no failures approximately
14 minutes 39 seconds after gate launch. The former 15-minute budget then
canceled the next module before the remaining checks could complete. The larger
total budget leaves room for those required phases; individual test deadlines,
scenario sizes, failure handling and evidence requirements remain unchanged.
Completion within 30 minutes still requires native verification; the retained
canceled run is not passing acceptance evidence.
The same former 15-minute aggregate budget canceled fk310 run
`61f708f8-1b7c-4445-8e93-788b4f7131e2-build-dnu0xyadnu4w-quality` after
successful race and root-module phases, only 30 seconds into the spawn-module
phase. Such cancellation is incomplete acceptance, not a passing result.

`make quality` (or `.\make.cmd quality` on Windows) runs revive lint, grain artifact
regeneration, race tests
for actor, actor/middleware/opentelemetry, actor/middleware/protozip, testkit,
eventstream, scheduler and examples/benchmark, the actor supervision regressions
with `GOARCH=386 CGO_ENABLED=0`, and uncached full root-module tests with vet,
followed by short tests with vet in
the actor-inprocess-benchmark, actor-spawn-benchmark and remote-benchmark example
modules. Root packages run serially because the
integration suites use fixed ports. Test JSON is translated into the existing
Faktorial evidence format; lint, service startup, cleanup, and test errors all
fail the gate. Lint failure does not suppress test execution. Infrastructure or
lint errors also prevent publishing comparable test-only baseline evidence.

In normal quality, read-only lint overlaps grain regeneration, service setup and
the test phases. Its process/result is joined even if service startup fails, and
before CLI smoke/profile work or final evidence publication. This avoids placing
the cold lint tool build and scan entirely before the other checks while keeping
profile captures isolated. Lint-only mode still runs just lint; coverage mode is
unchanged. All required checks, scopes, failure conditions and deadlines remain.

Grain regeneration runs `go run ./internal/grainregen -check` in an owned temporary
directory. It downloads pinned official protoc 29.3, builds the repository grain
generator and module-pinned protobuf Go generator, and compares maintained fixture
and example artifacts, normalizing checkout line endings. Missing download/tool
access, generation errors or stale output fail quality. It does not edit the
candidate. Root-module tests then compile the generated fixtures and exercise
normal RPC, caller errors, independent factories and controlled reentrancy.
See [grain compatibility](../../protobuf/protoc-gen-go-grain/COMPATIBILITY.md).

The repository-owned `.faktorial/main-verify.json` gives the complete command a
30-minute budget. This watchdog covers lint, service setup, Go suites, both .NET
acceptance phases and the required baseline/profile scenarios together. The
previous 15-minute budget canceled native runs as profile acceptance began,
before the final evidence could be published. Individual test and workload
timeouts are unchanged; cancellation or any failed check still prevents
acceptance. This budget is not a product latency threshold or a passing result.

Quality also builds the existing Go/.NET fixture against Proto.Actor .NET
`6a5706283022e865f0e490e85ec7a7c5f4f891e0` and runs the direct
`remote.TestDotNetRemoting` case with the `dotnet` tag. Git, a net8.0-capable
.NET SDK, .NET 8/ASP.NET Core runtime and GitHub/NuGet access are required.
The source checkout and copied fixture/build outputs live in an owned temporary
directory removed after the phase. The regular root tests remain unchanged;
this extra phase starts no cluster and selects no activation/failover tests.
The independent direct-remoting phase runs alongside the Go suites within the
same quality process, using allocated loopback ports and a private test report.
It is joined before baseline/profile work; only then are its results merged.
Failure to fetch, build, execute exactly one passing live case, or clean up
fails quality. Its unique test result joins the existing Go test evidence.
See [Go / .NET remoting compatibility](../../docs/remoting-dotnet.md).

Quality also requires real Go/.NET cluster acceptance. The runner fetches
Proto.Actor .NET revision `6a5706283022e865f0e490e85ec7a7c5f4f891e0` into
an owned temporary checkout, builds the checked-in gossip/activation fixture
for `net8.0`, and passes its absolute assembly path through
`PROTOACTOR_DOTNET_FIXTURE` to the tagged tests. Git, source/NuGet download
access, a .NET 8 or later SDK and the .NET 8 runtime are required. The build
limits referenced projects to `net8.0`; installing .NET 10 is unnecessary.
The phase runs only `TestDotNetLoopback`, `TestDotNetClusterRequests` and
`TestDotNetClusterFailover`, so it does not duplicate ordinary root tests.
Gossip, bidirectional requests and both failover directions must pass;
missing/skipped cases fail the gate.
Results join the existing Go test evidence, while fetch/build/cleanup errors
prevent complete acceptance. Temporary source, binaries and build outputs are
removed on every return. See [the fixture guide](../../cluster/testdata/gossip-dotnet/README.md),
[comparison](../../docs/cluster/placement-dotnet.md) and
[ADR 0009](../../docs/adrs/0009-native-dotnet-placement-acceptance.md).

The cluster .NET phase overlaps the Go test phases to avoid adding cold source fetch,
restore and compilation serially to the gate. Its fixtures use private source
and output directories, in-memory membership and dynamically allocated loopback
ports. Its result has a separate owner and is joined before CLI smoke/profile
acceptance; all errors, required scenario checks and counts are retained.
Root package tests remain serialized. Profile captures do not overlap this peer
phase or one another.

The 386 supervision phase executes the deterministic `TestExponentialBackoffStrategy_`
cases, including jitter endpoints, inactivity, pending restarts and duration
overflow. It requires a verifier host that can execute 386 binaries; compilation
alone or an execution error cannot pass. Failed, skipped, empty or incomplete
386 results fail quality. Supported-host actor race execution remains in the
race phase. Request canonical `.\make.cmd quality` on Windows for both phases,
lint and the service-backed full repository suites. Cross-compilation does not
substitute for execution.

Race/386 counts and skipped test identities from the race, 386 and module test
passes are printed after verbose benchmark output so retained log tails keep
these outcomes visible. Race/386 counts remain separate from module counts to avoid
duplicating test identities. Reporting does not suppress any test or benchmark
error; those errors still fail the gate.

Failed tests emit their diagnostics immediately as one `FAIL` line containing
JSON with `output` and `omitted_bytes`. Newlines are escaped so verbose package
output cannot consume the native log sink's line budget before assertions or
race reports are retained. The runner keeps the last 16 KiB per active test;
successful test output is discarded. Unattributed package diagnostics retain a
64 KiB tail, and an abrupt package failure also prints active-test diagnostics.
Omitted byte counts explicitly identify truncated diagnostics. This changes
logging only; incomplete streams and race failures still fail the gate.
The direct-remoting phase also appends its retained failure diagnostics to its
final error after profile work. This copy is capped at 16 KiB with an omitted
byte count so later verbose profile evidence cannot hide the assertion cause.

The runner first probes dedicated local test services: Consul must have an
elected leader at `127.0.0.1:8500`, etcd must report healthy at
`127.0.0.1:2379`, and ZooKeeper must establish a client session at
`127.0.0.1:8000`. Ready local services are borrowed and left running. Use
dedicated test services with no production data.

When services are missing, the verifier host needs Docker with Compose v2
supporting `up --wait`. The runner starts only missing services in an isolated
Compose project containing Consul 1.21.4, etcd, and ZooKeeper, waits for their
health checks, and removes its containers and volumes after tests or a startup
failure. Docker assigns a free loopback host port to each started service, so
concurrent quality projects do not compete for the default service ports.
The runner discovers these mappings, probes readiness at the selected endpoints,
and passes
`CONSUL_HTTP_ADDR`, `PROTOACTOR_TEST_ETCD_ADDR` and `PROTOACTOR_TEST_ZK_ADDR`
only to its test subprocesses. Standalone provider tests retain their existing
default endpoints when these variables are absent. Borrowed services are never
stopped by cleanup. ZooKeeper readiness uses the existing Go client dependency
and does not require optional four-letter admin commands such as `ruok`.
Missing Docker when needed or unhealthy services fail quality rather than
silently switching to short tests. Kubernetes integration tests retain their
existing environment-based skips when no Kubernetes service is configured.

When services need starting, the runner probes the selected Docker engine before
creating any Compose resources and requires a Linux server. On Windows, if that probe fails and the
current context selects `//./pipe/dockerDesktopLinuxEngine`, it starts the
installed Docker Desktop with `docker desktop start --timeout 120`, then polls
for a Linux server for up to two minutes. Each probe has a 15-second deadline
bounded by the overall readiness deadline. Launch acknowledgement alone does
not establish engine readiness. A final failure retains the last probe's stdout,
stderr and timeout cause. This happens inside the native quality run; a daemon
observed in an earlier agent session does not establish verifier readiness. Explicit
`DOCKER_HOST` overrides and other Docker contexts require their configured
daemon to be available; the runner never changes contexts or engine mode.

If automatic startup fails, start Docker Desktop as the verifier's user and
wait until `docker version` reports a server version before requesting native
quality again. Daemon readiness failures occur before tests execute; revive
warnings earlier in the log do not establish a lint command failure. Missing
prerequisites remain failures rather than silently switching to short tests.

`make lint`, `.\make.cmd lint`, and canonical quality share revive pinned to
`v1.15.0`, the unix formatter, and the full root-module package scope.
Each finding retains its path, location, rule and message on one line. This
avoids flooding the native log sink with multi-line lint presentation before
test results arrive. Lint rules and exit handling are unchanged. Test subprocesses
also print their command arguments at start and, after exit, their observed
counts and parser/process errors. These progress records identify the phase
reached during cancellation; they do not establish acceptance or replace the
complete native result.
Revive requires Go module download access on a cold cache. Both `-lint` and
`-lint-only` run lint without tests or services. Nested modules under examples
are outside the root module's `./...` test scope; the three benchmark modules
are explicitly included by the runner with read-only module resolution.
Legacy benchmark programs are not run. Quality additionally executes the two
unattended actor smoke presets twice each, validating exact work/results,
parameters, clean candidate identity and distinct run IDs without comparing
timings. Commands and short per-run results are printed. Complete sanitized
manifests, exclusion and publication receipts are saved outside tracked source
and retained once as `Baseline smoke evidence gzip part N/M` lines, using the
same bounded transport as profile receipts. Concatenate the ordered base64-decoded
parts and gunzip to recover the JSON receipt, including the evidence file's
basename, SHA-256 and exact byte count. No fields are dropped to meet the 24 KiB
transport budget; overflow or failed output fails quality. This replaces repeated
raw telemetry payloads that can displace earlier failures from the native log
tail. See [actor baselines](../../docs/benchmarks/actor-baselines.md).

Smoke scenarios build each workload once with read-only module resolution and
VCS stamping in the clean candidate clone, then launch that private executable
in a fresh process for every baseline and telemetry scenario. This avoids
repeated `go run` build/link overhead within the native command budget. Workload
parameters, scenario counts, source attestation and validators are unchanged.
Build failure fails the gate; executables are removed with joined cleanup on
every exit. Logged workload executable names are sanitized replay placeholders.
Profile acceptance reuses the same exact-candidate executables prepared for
smoke acceptance, eliminating a second build of each workload. Every scenario
still starts a fresh process with its own run identity, collectors and output.

The same clean candidate clone also owns matched measure baseline/CPU/memory
runs for both actor workloads and separate block smoke runs. Native profile
acceptance uses one warm-up and one measured iteration at the full measure
workload size, identically for each baseline/CPU/memory process. It avoids
repeating performance measurements within the full gate; manual profiling and
the measure preset still default to five measured iterations. It verifies sample
adequacy, separately reconciles allocation and in-use values and all summary
costs against raw profiles, and executes pprof top for every sample type. Native
types/units, collector periods, positive record counts and the entire ordered
top-ten list must match independently decoded bytes. Deterministic adapter
fixtures use known costs and deliberate evidence mutations without calling the
summary producer as their oracle. Every real CPU/memory capture also exercises
missing, corrupt, truncated, empty-sample and undersampled copies through the
analysis boundary; all must reject without metrics.
Only sanitized commands, manifests, invalid-case receipts, per-type hotspot
findings and numeric/function top rows are printed
and saved as `actor-profiles-*.json` in the evidence directory (OS temporary
fallback). Raw profiles and executables are private and removed on every exit.
The final numbered `Profile acceptance evidence gzip part i/n: <base64>` lines carry the entire
saved array plus its generated basename, SHA-256 and exact byte count, allowing
later stages to retain the sanitized evidence without finding a temporary
directory or reconstructing progress messages. No local paths enter this record;
log output errors fail acceptance. Truncated/unavailable logs remain incomplete.
Decode all base64 parts in order, concatenate, decompress gzip, then parse JSON.
Parts carry at most 2048 compressed bytes; the complete formatted transport is
capped at 24 KiB before output, leaving space for native prefixes and the gate
result within a 64 KiB retained read. Overflow fails quality without emitting
partial parts or dropping evidence fields. Saved JSON bytes and digests are unchanged.
The JSON is written only after every capture succeeds; logs retain completed
steps on earlier failures. Profile/cleanup errors fail quality; no timing/speedup
comparison is asserted. Known failure statuses are retained, including linkage
and sampling mismatches; unrecognized output is `unavailable`. See
[actor profiles](../../docs/benchmarks/actor-profiles.md) for scope and retention.

Each actor workload also runs instrumented with export off, then with export to
an owned local HTTP sink, followed by a 503 sink that must fail with exit 1.
Quality validates the posted actor spans/logs against
the manifest, verifies correlation/parentage and sampling counts, and retains
mixed-service/run exclusion evidence in the same artifact. No schedules or
extra verifier recipes are involved. See
[actor telemetry](../../docs/benchmarks/actor-telemetry.md).

Real CPU/memory and successful export-on telemetry outputs also pass through
the repository publication-input staging boundary. Telemetry includes mixed
tooling/other-run signals. Retained `publication_input` evidence records
sanitized output, identical retry reuse and rejection of changed/incomplete
input with no duplicate artifacts. This does not validate native fact receipts,
checkpoints or lineage and does not activate collectors. See
[actor facts](../../docs/benchmarks/actor-facts.md) for the pending platform
operations, original automation configuration and rollback instructions.

The opt-in [self-termination wait analyzer](../analysis/selfterminate/README.md)
checks actor `Receive` methods for synchronous waits on their own termination.
It is independently runnable and does not change the default revive lint
policy. Its fixtures and real-actor-package command smoke test run as part of
the root-module tests.

## Coverage

Run `make coverage` or `.\make.cmd coverage` for a separate, instrumented
pass over the root Go module. Inspect the result with
`go tool cover -func=coverage/go-coverprofile.out`. Each package measures its
own statements. The nested example modules have independent module paths
and are outside this report. Use `make quality` for lint and the complete
repository test gate.

Coverage uses the same service checks, package serialization, vet and
uncached tests as the root quality pass. The runner stages the profile
privately. Failed tests, an entirely skipped suite, a broken result stream
or service cleanup failure prevent publication. On failure a previous
local profile may remain from an earlier successful run.

The root `coverage-evidence.json` declares the portable worker command.
Faktorial sets `FAKTORIAL_COVERAGE_OUTPUT_DIR` for each revision. The worker
reads `coverage-native/go-coverprofile.out` inside that directory and binds
the measurement to the checked-out revision. The same instrumented run
supplies optional test statistics for coverage. A complete stream with
failing tests records their package and test names, then rejects the
profile. Returned prerequisite, incomplete-stream and service cleanup errors
best-effort write their concrete reason to
`go-tests.quality-evidence.json` in the capture directory, using the existing
`quality-evidence.v1` `translation_failed` envelope without a test payload.
They still reject the profile. Failure to write evidence retains the original
coverage error and prints an additional diagnostic; optional statistics never
invalidate otherwise valid coverage. With no capture directory, failure reasons
remain on stderr. External termination may prevent final evidence from being
written. The coverage pass neither runs ordinary quality nor changes tracked
source files.
