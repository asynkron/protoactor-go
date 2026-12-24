# Correlated actor benchmark telemetry

Both apps support `-instrumented` with the existing smoke/measure presets.
No-argument examples and baseline runs keep their existing behavior. Baseline
does not install telemetry; instrumented runs reject CPU/block/memory profiling
flags. Never combine instrumented timings with baseline or pprof measurements.

Run from a clean, normally cloned checkout with Go VCS stamping, as described in
[actor-baselines.md](actor-baselines.md). Keep generated manifests outside that
checkout. PowerShell examples (each command emits one JSON manifest to stdout):

```powershell
# Local capture, external export OFF; no sink needed.
go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=smoke -instrumented -telemetry-samples=32
go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=smoke -instrumented -telemetry-samples=32

# Export ON; start an automation-owned JSON receiver at this address first.
go -C examples/actor-inprocess-benchmark run -mod=readonly -buildvcs=true . -preset=smoke -instrumented -telemetry-samples=32 -telemetry-endpoint=http://127.0.0.1:4319/benchmark
go -C examples/actor-spawn-benchmark run -mod=readonly -buildvcs=true . -preset=smoke -instrumented -telemetry-samples=32 -telemetry-endpoint=http://127.0.0.1:4319/benchmark
```

Omit `-instrumented` and telemetry flags for baseline commands. Supplying
telemetry flags without instrumented mode is an error. No schedules change.

## Identity and collection boundary

The manifest retains `protoactor.workload-run.v1`, sets `mode=instrumented`, and
adds a `telemetry` object conforming to
[benchmark-telemetry.v1.schema.json](benchmark-telemetry.v1.schema.json).
Baseline manifests omit it. The services are `protoactor.benchmark.ping` and
`protoactor.benchmark.spawn`, never Faktorial services.

Each span and structured log carries the same explicit service, manifest run
ID, workload, measured clean checkout revision and configuration ID. The latter
is SHA-256 of Go's compact JSON encoding of an ordered object with `parameters`
(the manifest parameters), `sampling_policy`, `sample_limit`, `export_enabled`.
Endpoint addresses are deliberately excluded; export on/off remain distinct.
These are resource attributes and bounded evidence fields, not metric labels.

The summary gives both signals the manifest's UTC run window, including setup,
warm-up and joined teardown. Collection covers **measured receives only**:

- Ping: `ping.start` and both directions of `ping.message`.
- Spawn: `spawn.request` in every tree actor and `spawn.result` in parents.
- Warm-up, lifecycle/control messages and the final response collector are
  excluded. Spawn props recursively share the same run budget.

`first-N-measured-receives-per-run/v1` selects the first N eligible receives
across all measured iterations, with N in 1..256 (default 32). Selection is
synchronized; concurrent ordering varies and later iterations can have no
remaining receive samples. `eligible_receives = sampled_receives + sampling_drops`.
Sampling drops are intentional unsampled work, not lost export. There is one
structured `actor.receive.completed` log per selected receive that returns.

The existing actor OTel receiver middleware owns actual receive spans. Sender
middleware propagates the active context from the external iteration root and
through actor sends. Every measured iteration has an independent trace root;
sampling does not admit a tooling trace parent. Unselected receives propagate
their inbound parent without allocating more spans/logs. Parent spans can end
after their children. Correlate by the pair `(trace_id, span_id)`, then follow
`parent_span_id` to an exported iteration root in that trace. Span/log timestamps
are UTC; the log falls within its completed actor span.

No payload values, actor addresses/PIDs/types, machine paths, headers, endpoint
addresses, response bodies or arbitrary attributes are serialized. Operations
and event names come from a fixed vocabulary. The OTel SDK's local sink projects
completed spans onto allowed fields, instead of serializing SDK objects.

## Export and collector contract

An empty endpoint disables external export while retaining bounded local spans
and logs in the manifest. An explicit HTTP(S) endpoint receives **one JSON POST**
of the telemetry summary, with `Content-Type: application/json`. This is a
versioned sanitized transport, **not an OTLP endpoint**. There is no implicit
environment-based endpoint, proxy, authentication, redirect or retry. URLs with
userinfo, query strings or fragments are rejected. Use an automation-owned
receiver; deployment credentials and downstream scheduling are outside scope.

After all actors/trees join, the SDK flushes and shuts down. Cleanup/export gets
a separate five-second context independent of workload cancellation. No exporter
goroutine or pending queue survives return. Collection is bounded to N receive
spans, N logs, and at most 100 measured iteration roots. The complete POST is
limited to 1 MiB. HTTP transport connections close on completion or failure.

The POST snapshot says `export_status=pending` with zero acknowledged counts.
A 2xx acknowledgement changes the final manifest to `success`, with exported
span/log counts. This attests HTTP acknowledgement, not persistence at the
receiver. A transport/non-2xx/flush/shutdown/correlation failure makes the run
fail, sets `export_status=failed`, records export drops and returns a nonzero
exit. Export drops count retained records without acknowledgement; a transport
failure can occur after the sink received them, so they are not proof of data
loss at the sink. No remote response text or URL is retained. Off means `disabled` and zero
exported counts, even though local capture remains available.

`workload_status` separately reports workload/accounting/source-check success:
a cancelled or failed workload may still successfully export its partial
telemetry. The final manifest status and post-run source check remain
authoritative for accepting a workload measurement. A successful export never
makes incomplete work a successful benchmark.

The strict repository publication-input consumer is documented in
[actor-facts.md](actor-facts.md). Native source activation and fact acceptance
remain pending; a successful JSON POST alone does not complete that switch.

Downstream consumers should require successful workload and export status when
claiming exported completed work, match the summary identity to its manifest,
and select signals using `benchmark.SelectSignals`. It compares **all** identity
fields, discards foreign service/run/configuration records, and rejects broken
parentage, duplicate IDs, missing/duplicate logs, invalid timestamps or excess
selected records. It does not infer a benchmark run from a project-wide trace
search. It returns only the bounded sanitized signal types.

## Native verification and retained evidence

On Windows, `.\make.cmd quality` owns lint, full repository tests, race coverage,
both nested benchmark modules and CLI smokes. `.\make.cmd lint` is the lint-only
entry point. Agents hand these to Faktorial's native verifier; they do not run
tests or acceptance commands in their stage session.

The existing clean-candidate clone smoke owner now runs each baseline twice,
then instrumented export-off, export-on and rejected-export commands for each app. Its
HTTP test sink verifies the exact posted summary against the final manifest,
with only acknowledgement/drop fields changing. A 503 sink must produce exit 1,
a failed manifest and explicit export drops. It validates real actor span/log
correlation and ancestry and feeds mixed sink input through `SelectSignals`,
adding one unrelated `faktorial.worker` service and one other run. The retained
selection excludes both. Evidence prints commands and sanitized manifests and
is saved as `actor-baselines-*.json` under `FAKTORIAL_QUALITY_EVIDENCE_DIR` (or an
OS temporary directory). These generated records stay outside Git.

Deterministic owner tests additionally cover HTTP failure, cancellation-triggered
actor cleanup before export, sample limits, recursive descendant parentage,
disabled export, baseline provider isolation, unsafe options and invalid joins.
They use actual actor completion/cancellation signals and injected sink status;
timeouts guard hangs and never assert machine speed. Existing work-count and
middleware lifecycle/propagation tests remain the owners of those contracts.

Runtime observations and test results are unverified until the native gate
executes this candidate. See [ADR 0005](../adrs/0005-bounded-benchmark-telemetry.md)
for global SDK ownership and transport limits.
