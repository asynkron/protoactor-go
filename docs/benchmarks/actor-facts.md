# Actor benchmark publication inputs and pending automation switch

**Activation is pending.** Repository staging does not activate a pprof
collector, rebind fk10/fk11, publish a fact.v2, validate native fact graphs,
advance checkpoints or change fk18. No real-sample acceptance is claimed here.

## Prerequisites and revision

The task checkout began at `bc498481093bb6f3236d722a8c6761ce718817ce`.
fk176 records quality pass candidate
`13f6987de88bc7922a755be88fb511b8553a82a6` and dev merge
`8fb0f0ccc3ab7e305371cd5eb93e6002620b64ad`. fk177 is closed, but its
delivery receipt has no retained quality run or matching merge receipt.
Closure alone does not establish verified samples on dev.

The existing profiling delta from fk177 candidate
`a48534dcdd211ad9513be964cc20101d183bc0c7`, relative to shared base
`fbe145df8dec40b8386111bcf4130d3fae575a22`, is integrated here. Its
[profile contract](actor-profiles.md), independent artifact reconciliation and
native commands remain the owners of CPU/memory capture. The current native run
must establish this candidate's runtime result; it cannot establish fk177's
original delivery retroactively.

Use the [profile commands](actor-profiles.md#repeatable-commands) and
[export-on telemetry commands](actor-telemetry.md) from a clean normal clone of
the measured commit. The final manifest, not the pending HTTP POST, is the
staging input. All execution belongs to the native quality verifier. CPU and
memory run separately, each with a matching uninstrumented baseline. Telemetry
is a third measurement mode. Raw profiles/binaries/manifests stay outside Git
and public facts.

## Repeatable staging contract

The root-module command takes one final manifest and an independently chosen
full measured SHA. The native candidate owner supplies the SHA; do not trust an
arbitrary revision from an untrusted manifest. Create an existing private
directory outside the measured checkout on a filesystem supporting exclusive
hard links (for example local NTFS):

```powershell
go run -mod=readonly ./cmd/benchmark-observation -manifest="C:/private/run/ping-cpu.json" -revision=<measured-full-sha> -output-dir="C:/private/staging"
go run -mod=readonly ./cmd/benchmark-observation -manifest="C:/private/run/ping-memory.json" -revision=<measured-full-sha> -output-dir="C:/private/staging"
go run -mod=readonly ./cmd/benchmark-observation -manifest="C:/private/run/ping-instrumented-final.json" -revision=<measured-full-sha> -output-dir="C:/private/staging"
```

Repeat for spawn. These are usage examples, not agent-session execution
instructions. The command does no network access. The Go contract is
`benchmark.Observation` in `examples/benchmark/observation.go`.

The decoder requires a single known-field manifest at most 2 MiB. The producer
checks schema, success, measured revision, complete warm-up/measured iterations,
exact work, totals, units, ordered UTC intervals and supported runtime metadata.
Zero elapsed measurements remain legitimate when completed work fits within
clock resolution; speed is never an acceptance threshold.

Prepared inputs contain:

- Schema/state (`protoactor.benchmark-observation.v1`, `prepared`), kind, mode,
  run ID, measured SHA, configuration ID and resolved parameters.
- OS, architecture, Go version, logical CPU count and GOMAXPROCS. Free-form CPU
  descriptions are omitted; this cannot establish equal hardware.
- UTC window and SHA-256 of the decoded manifest's compact Go JSON. The digest
  binds the full input, including excluded mixed records. Retain the original
  manifest privately for native reconciliation.
- For CPU/memory: artifact digest/byte count, capture scope, sampling settings,
  separate sample types/units/totals, positive stack-record counts and bounded
  flat/cumulative costs. Allocation is process-lifetime; live heap is
  post-cleanup forced-GC state. Cumulative rows overlap; do not sum them.
- For telemetry: explicit benchmark service and all identity fields, run window,
  sampling policy/limit, expected eligible counts derived from completed work,
  sampled/drop/export accounting and selected correlated signals.

Selection reuses `SelectSignals`, excluding foreign service, run, workload,
revision and configuration records. Matching records outside the window fail.
Logs must correlate to actor spans and exported iteration ancestry; every
measured iteration needs a distinct root. Require final successful export with
all selected records acknowledged and no export drops. Empty, incomplete,
local-only or pending-POST input cannot produce a prepared result. HTTP success
still does not establish durable ingestion.

The filename key is SHA-256 of `kind + "/" + measured_sha + "/" + run_id`.
Identical retry reuses immutable bytes; changed input at that identity conflicts.
A synced temporary file is installed atomically, then removed on return.
Failed validation/installation cannot change checkpoints or publish healthy
facts. Use a private, trusted staging directory. Crash-orphaned temporary files
remain private cleanup artifacts, never publication inputs.

## Native quality and unmet platform acceptance

`.\make.cmd quality` retains ordinary lint/full repository/service tests,
nested modules and existing CLI acceptance. Its clean candidate clone runs
real CPU/memory captures and export-on/off telemetry for both workloads.
Private profiles are reconciled independently and inspected with pprof, then
valid CPU/memory inputs are staged. Export-on telemetry staging also receives
mixed real signals plus tooling and other-run records. The gate retries inputs,
rejects changed/incomplete input and checks that one immutable file remains.
Owner tests cover invalid revision/configuration/window, profile, coverage,
sampling and decoding without timing thresholds.

Generated `actor-baselines-*.json` and `actor-profiles-*.json` in the native
`FAKTORIAL_QUALITY_EVIDENCE_DIR` retain `publication_input` observations and
replay/rejection outcomes outside Git. Their `native_fact_acceptance` explicitly
remains unavailable. Ordinary quality cannot discharge these requirements:

| Required platform operation | Current boundary | External work needed |
| --- | --- | --- |
| Durable benchmark summary ingestion/readback | Only JSON POST/local capture contract exists | Supported authenticated ingress/readback with final manifest, run, revision and immutable artifact provenance |
| Pprof and benchmark OTel source binding/filter mutation | No advertised pprof source or binding/filter operation | Native collector capability and project permission; prompt edits cannot change native sources |
| Native fact/receipt/checkpoint/lineage validation | No fact-specific acceptance tool or closed recipe exposed | Native-worker real-sample/mixed-input/replay/incomplete-input acceptance, including publication/checkpoint failure observations |
| Activation and effective binding readback | No supported mutation/readback contract | After acceptance, native switch with effective source, cadence and checkpoint identities |

These are capabilities outside this library repository. No platform operation
is queued or approval implied. Failed reads remain unavailable, never evidence
of no change or permission to advance a checkpoint.

## Original configuration, activation and rollback

[fact-automation-original.json](fact-automation-original.json) records the full
original bodies, native bindings, enabled state, recurrence and template IDs
read through `get_task` for fk10/fk11/fk18 before any configuration mutation.
No configuration mutation has been made. All three are enabled every 4h:

A final `get_task` readback on 2026-12-24 confirmed the template IDs, full
bodies, titles, enabled state, recurrence, child type and bindings equal the
original snapshot for all three templates. This confirms unchanged live
configuration, not a completed source switch.

| Template | Binding | Existing checkpoint |
| --- | --- | --- |
| fk10 | v1 otel-logs, 30-minute lookback | otel-logs-20261224t095443z |
| fk11 | v1 otel-traces, 30-minute lookback | otel-traces-20261224t105441z |
| fk18 | v1 synthesis | Direct merged evidence IDs; no benchmark checkpoint introduced |

Existing checkpoints live under `docs/control-center/checkpoints/`; their
immutable receipts and facts remain history. Last saved broad outcomes fk199
and fk200 stay tooling observations. Preserve `level-1-otel-attribution-limits`
and `otel-traces-20261223t192733z` unchanged.

Before activation, obtain native acceptance for both workloads at a known
measured dev revision. Record actual verification IDs, artifact/evidence links,
source bindings, source-specific cursor identity, fact/receipt/lineage outcomes
and effective configuration readback. Identical retry must publish no duplicate.
Invalid, missing, unauthorized, partial or failed reads and failed writes must
leave publication/checkpoints unchanged. Local staging cannot replace this proof.

Only then enable the accepted benchmark sources and retire superseded broad
collection without deleting history. Keep the 4h cadence and unrelated defaults.
Distinct pprof/benchmark logs/benchmark traces sources require separate native
checkpoints; never reuse tooling cursors or guess their schema.

Apply this **pending fk18 synthesis guidance** with the accepted switch,
retaining its original body and binding:

> Treat historical project OTel facts as tooling evidence. Compare actor
> workloads only through native-accepted receipts with exact workload,
> configuration, measured SHA, environment, UTC window, sampling and coverage
> provenance. Baseline, profiling and instrumented measurements are distinct
> modes: instrumented/profiled elapsed times are not baseline speedups. Keep
> CPU, process-lifetime allocation and post-cleanup live heap separate. Never
> sum overlapping cumulative costs or derive fleet/latency conclusions from
> bounded first-N receive samples. Require comparable workload parameters and
> independently established hardware/toolchain comparability. State missing
> evidence explicitly, verify immutable direct inputs and preserve lineage.

If the native switch fails, retain current configuration and original cursors.
After a future switch, rollback through the supported native binding owner:
disable new producers, restore fk10/fk11/fk18 bodies/bindings/enabled state/cadence
from the snapshot, and read back effective templates. Preserve all old/new
immutable evidence and each source's last accepted checkpoint. Do not rewind a
cursor or copy a benchmark cursor into a tooling source. Reconcile concurrent
template edits before rollback. No rollback execution is needed or claimed here.
