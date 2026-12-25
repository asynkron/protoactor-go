# Grain generation and generated runtime performance audit

Historical audit at fk62. The subsequent [fk308 compatibility inventory](COMPATIBILITY.md)
repairs the unknown-index reply and factory-ownership findings, adds generated
runtime coverage and a regeneration phase to current canonical quality. The
observations and verification limits below describe the original audit revision.

Task: fk62. Requirement: fk49 / Performance / manual/fk49. Audit domain:
`compliance`, `go`. Source review began at
`5366289649febfa71c1a71bad98a74d31838fe49`.

The requirement is to investigate CPU and memory effects in this performance
critical framework and avoid core performance degradation. This report covers
the generator and existing generated grain adapters, not ordinary protocol
`*.pb.go` implementations or the other fk50 runtime audit owners.

## Inspected scope

Generator implementation and supporting inputs:

- `generate.go`, `template.go`, `main.go`, `version.go`;
- `templates/grain.tmpl`, `templates/error.tmpl`;
- `generate_test.go`, the added `template_test.go`;
- `options/options.proto`, `README.md`, `Makefile`, `protoc-gen-go-grain.sh`;
- `test/hello/hello.proto`, `test/hello/hello_grain.pb.go`;
- `test/reenter/hello.proto`, `test/reenter/hello_grain.pb.go`;
- `test/multi-services/services.proto`, `test/multi-services/services_grain.pb.go`;
- `test/error/error.proto`, `test/error/error_grain.pb.go`.

All paths above are relative to `protobuf/protoc-gen-go-grain/`. Ordinary generated
message implementations are fixture dependencies, not optimization targets.

Existing example output inventory was complete for the visible filename query
`_grain.pb.go`. The following production contracts were reviewed:

| Repository-relative file | Review |
| --- | --- |
| `examples/cluster-basic/shared/protos_grain.pb.go` | Header/package only; no emitted grain runtime |
| `examples/cluster-gossip/shared/protos_grain.pb.go` | Header/package only; no emitted grain runtime |
| `examples/cluster-reentrancy/hello_grain.pb.go` | Full synchronous/future/reentrant adapter |
| `examples/cluster-error-response/protos_grain.pb.go` | Full error helper and synchronous/future/reentrant adapter |
| `examples/cluster-pubsub/protos_grain.pb.go` | Full synchronous adapter |
| `examples/cluster-broadcast/shared/protos_grain.pb.go` | Targeted client signatures, indexes, serialization, timeout, malformed-input and error paths across two services |
| `examples/cluster-grain/shared/protos_grain.pb.go` | Same targeted runtime paths |
| `examples/cluster-metrics/shared/protos_grain.pb.go` | Same targeted runtime paths across three methods |
| `examples/cluster-restartgracefully/shared/protos_grain.pb.go` | Same targeted runtime paths across three methods |

Read-only owner context: `cluster/grain_context.go`, `actor/actor_context.go`
(`ReenterAfter`, continuation handling), `actor/actor_context_test.go`
(`TestActorContinueFutureInActor`), and the reentrancy/error examples' `main.go`.
Root `Makefile`, `make.cmd` and `internal/quality/main.go` were inspected for
verification scope. Adjacent owners were not edited; broad naming/test cleanup
is outside this slice.

## Findings and disposition

### Repeated template parsing: repaired

Previously, every service render parsed `grain.tmpl` and every error-enum render
parsed `error.tmpl`. For S services and E error enums this repeated parsing work
S and E times, in addition to the necessary descriptor traversal and output
execution. Each parse constructs a template tree that then becomes garbage.

`template.go` now lazily parses each embedded template once using standard-library
`sync.OnceValue` and `template.Must`. A template that is never used is not parsed.
Parsed templates are read-only after construction; every execution still uses
its own buffer and descriptor argument. No descriptors, response contexts or
output buffers are cached. There are no new goroutines, timers, file handles,
pools or dependencies. Existing panic handling for invalid embedded templates
and execution failures remains fail-fast.

This removes repeated parse CPU work and temporary parse-tree churn by source
inspection. The tradeoff is retaining at most the two parsed trees for the
generator process lifetime rather than allowing a tree to be collected after
each render. Embedded source strings were already retained. Single-render total
CPU/heap improvement, peak heap size and wall-clock magnitude are unmeasured;
this is not a claim that every generation invocation uses less resident memory.
Per-render buffer growth, output strings, descriptor traversal, name conversion
and protogen's generated-file formatting remain proportional to input/output.

The lazy cache applies to template rendering only. It does not declare the
entire generator (including its existing shared name casers) safe for concurrent
use. No output template, API, method index or error reason changed, so existing
generated output needs no regeneration. The fixture Makefile also runs ordinary
protobuf generation; it was deliberately not used to create unrelated output
churn.

### Emitted serialization and dispatch: retained

Each client call marshals its request with `proto.Marshal`, creates a
`cluster.GrainRequest` with the original descriptor method index and passes the
call options through to `Request` or `RequestFuture`. Server dispatch uses a
method-index switch, creates the concrete request and unmarshals its bytes.
Request bytes, envelopes and decoded messages are source-visible allocation
sites; compiler escape decisions and actual allocations per operation are not
measured here. Response transport/serialization, retries, future management and
cluster routing belong to neighboring runtime owners.

Streaming methods are skipped without renumbering later methods. Method order
is therefore wire compatibility state: reordering a service's descriptor can
change identities and requires separate compatibility work. An unknown method
index currently falls through without a reply, potentially making a caller wait
for its configured timeout. This is an existing compatibility/diagnostic risk,
not evidence that template reuse introduced extra CPU work; changing rejection
semantics is not necessary for this repair and is not included.

The synchronous adapter returns the declared response or `GrainErrorResponse`,
wraps request errors and rejects unknown response types. Future calls return the
future to the caller without the synchronous response-type conversion.
Malformed protobuf data is logged and produces `INVALID_ARGUMENT`, including
decoded argument text in metadata. Formatting, argument stringification and
metadata maps are on error paths, rather than successful dispatch. Application
errors use `cluster.FromError`; generated `ErrX`/`IsX` helpers preserve enum
string reasons and nil-error behavior. No speculative pooling, serialization
rewrite or error-protocol change is warranted by the available source evidence.

### Reentrancy, retained context and lifecycle: retained

Generated reentrant dispatch supplies a response closure capturing
`cluster.GrainContext`, an `onError` method value retaining the generated actor,
and the same context to the application. Such callbacks can keep the context,
actor and reachable cluster/request state alive for as long as application or
future code retains them. Closure heap allocation and leak magnitude cannot be
deduced from their presence alone.

The supported callback usage is inside `ctx.ReenterAfter`. The actor owner saves
the originating message/envelope and restores it while executing the continuation
in the actor context, then clears it. That source contract explains why using
the captured context can respond to the original sender despite intervening
messages. Arbitrary invocation from another goroutine or after unrelated message
processing is not established as safe. No evidence here justifies replacing this
ownership with a separately captured sender or a background callback. The
generator optimization adds no runtime captures or lifetime extensions.

`ClusterInit` constructs the grain context and inner grain, calls `Init` and
sets a receive timeout only when positive. Receive timeout poisons the actor;
`Stopped` calls `Terminate`. Auto/system messages are ignored and other messages
go to `ReceiveDefault`. Factories remain package-level per service and should
be configured before use. The generated adapter has no additional cleanup
resource of its own. Runtime future/continuation cleanup, timeout scheduling,
shutdown and remote delivery guarantees remain with their fk50 owners; they
were not executed or globally certified by this review.

## Instrumentation and architecture

Synchronous request logs are gated by `cluster.Config.RequestLog` and identify
identity, kind, method and request. They can add payload formatting/retention
cost when enabled; the future adapter does not emit this request log. Malformed
protobuf logging is useful for diagnosis but can become excessive under repeated
invalid traffic. No evidence here calls for new per-request logs or for removing
these existing diagnostics. Payload redaction, rate limiting and cross-cutting
logging policy remain with the instrumentation/support owner.

The generator/templates own no spans or metrics. Generation profiling and
runtime throughput/allocations under representative workloads would be useful
if an actual performance question arises; adding per-render counters or vanity
telemetry would not answer that question. Cluster/actor/transport instrumentation
is outside this slice.

No C4 architecture-view update or ADR is needed: template parse reuse is a local
implementation detail within the existing generator process. It changes no
component, port, dependency, generated runtime interaction or ownership boundary.

## Coverage and verification limits

The existing `Test_toCamel` cases protect independent public error-name
transformations and contain no sleeps or speed assertions; they are retained.
The four fixture families supply concrete compile consumers, not behavioral
tests or benchmarks. No generator benchmark was found in the bounded test-file
scan. The actor owner's `TestActorContinueFutureInActor` already checks that a
reentered reply reaches the original caller; it does not certify every generated
error/lifecycle path.

Added deterministic owner-boundary coverage:

- `TestServiceRendering`: repeated distinct fixed service descriptions, normal
  versus reentrant public signatures, optional future APIs and request indexes;
  parallel cases also exercise independent render buffers.
- `TestErrorRendering`: repeated distinct error descriptions, public helper
  signatures and enum reasons, with no cross-render declarations.
- `TestGenerateFileMethodIdentity`: a fixed protobuf descriptor with two services
  and a skipped streaming method preserves service-kind identities and both
  client and server wire indexes.

These tests parse generated Go and compare independently specified API/protocol
contracts, not entire source snapshots, template-cache fields or parse counts.
They have no sleeps, timing thresholds or mock implementations of the product.
No test deletion was warranted. They do not execute remote transport or prove
all generated runtime paths; unchanged templates and owner coverage bound the
compatibility assessment.

A native QuickDup scan of this generator's non-generated production Go found
one six-line pair: the two render methods' buffer/execute/trim/error handling.
That small typed boundary is intentionally retained rather than adding a generic
render abstraction. The scanner excluded tests and generated protobuf files;
its result is not a claim about their duplication.

Only formatting and `git diff --check` are agent-owned checks for this delivery.
Tests, builds, lint and typechecks were not run in the agent session. Request
ordinary native `run-quality` targeting review after commit. Unlike the older
Investigation snapshot, this checkout includes `make.cmd quality` and the root
`quality` target. Their current owner runs root-module short tests with vet;
that is not a separate `make lint`/revive run or proof of all service-dependent
tests. Nested example modules are not included by root `./...`. Legacy `make
test` also excludes examples, persistence and scheduler. Consul-dependent and
other service-dependent cases, any short-mode skips, nested example execution,
full-suite/lint completeness and CPU/heap profiles remain unknown until supported
verifier evidence establishes them. No local Consul agent was started here.

Bounded conclusion: the identified repeated-parsing cost is removed without
changing emitted runtime code. Source review finds no added runtime CPU work,
serialization, allocation site or retention path. This supports a narrowly
scoped no-core-degradation assessment, subject to native functional quality;
it is not a measured global performance guarantee. Revisit with representative
profiles if generation memory, runtime serialization, invalid-index traffic or
long-lived callbacks become a demonstrated operational issue.
