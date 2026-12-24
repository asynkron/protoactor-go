# ADR 0007: Stage attributable benchmark inputs before native fact activation

Status: accepted for repository preparation; live activation pending

## Context

The fk10/fk11 collectors observe project tooling. Their immutable historical
facts retain that meaning. Benchmark JSON export is not OTLP; HTTP
acknowledgement does not prove durable ingestion. The active project capability
exposes no benchmark collector binding/filter mutation, pprof source, summary
ingestion/readback, or native fact receipt/checkpoint/lineage acceptance operation.
A generic task body edit cannot supply these capabilities.

## Decision

Reuse fk177's profiling implementation and fk176's telemetry runner. Prepare
strict, sanitized `protoactor.benchmark-observation.v1` inputs from final
successful manifests at an independently selected measured revision. Retain
CPU/memory sample types and capture scope. Validate telemetry identity, work
counts, sampling, acknowledgements, window and correlation before staging.
Require external export success for telemetry publication inputs. Local-only
capture remains diagnostics and cannot attest ingestion.

Staging has a stable key per evidence kind, measured SHA and run ID. Install
complete bytes using an exclusive hard link from a synced temporary file.
Identical retry reuses the destination; conflicting bytes fail. Unsupported
filesystem atomic installation fails closed. This is staging idempotency,
not native publication or checkpoint semantics.

Do not introduce a pretend fact source, receipt schema, checkpoint store or
platform ingress. The native owner must validate and publish actual facts with
immutable receipts, independent source checkpoints and lineage before any
collector switch. Leave live bindings and synthesis configuration unchanged
until that acceptance exists. Keep rollback configuration and activation steps
in [actor-facts.md](../benchmarks/actor-facts.md).

## Consequences

Ordinary native quality can reconcile real private profiles and exercise
sanitized staging, mixed-input exclusion, replay, conflicts and incomplete work.
It cannot certify native fact acceptance or live configuration. Those operations
remain explicit pending platform work. Library defaults, unrelated schedules and
historical facts stay intact. The existing owner cleans up raw profiles.

The public environment omits free-form CPU descriptions. Matching
OS/architecture/Go/scheduler metadata alone does not establish hardware or
statistical comparability; native provenance must support that conclusion.
