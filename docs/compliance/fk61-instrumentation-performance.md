# Middleware, instrumentation and support performance audit

Task: fk61; parent: fk50. Requirement: installed fk49 **Performance**,
source `manual/fk49`. Required task labels `compliance` and `go` are present.
Build inspection base: `9e0cfba1f9d1625985b497786ad860be5b029d23`.
The newer actor and remote audit commits did not change this bounded surface.

Proto.Actor is performance critical. Core changes require CPU and memory
investigation and must not introduce performance degradation. This is a source
audit with bounded repairs, not evidence of a framework-wide performance
guarantee. No tests, lint, builds, benchmarks or profiles ran in the agent
session. Timing, allocation counts, contention and service availability remain
unmeasured; native quality is requested separately.

## Scope and inspected files

The assigned directories include source and tests; no generated protocols were
found in these directories. Every existing scoped file listed below was read.
The actor middleware-chain implementation remains fk52's integration boundary;
remote and cluster runtime implementations remain their respective audit owners'.

```text
actor/middleware/logging.go
actor/middleware/opentelemetry/activespan.go
actor/middleware/opentelemetry/envelope.go
actor/middleware/opentelemetry/logger.go
actor/middleware/opentelemetry/middlewarepropagation.go
actor/middleware/opentelemetry/parentspan.go
actor/middleware/opentelemetry/receivermiddleware.go
actor/middleware/opentelemetry/sendermiddleware.go
actor/middleware/opentelemetry/spawnmiddleware.go
actor/middleware/opentelemetry/stoppingspan.go
actor/middleware/opentelemetry/tracing_test.go
actor/middleware/opentracing/activespan.go
actor/middleware/opentracing/envelope.go
actor/middleware/opentracing/logger.go
actor/middleware/opentracing/middlewarepropagation.go
actor/middleware/opentracing/parentspan.go
actor/middleware/opentracing/receivermiddleware.go
actor/middleware/opentracing/sendermiddleware.go
actor/middleware/opentracing/spawnmiddleware.go
actor/middleware/opentracing/stoppingspan.go
actor/middleware/opentracing/tracing_test.go
actor/middleware/propagator/middlewarepropagation.go
actor/middleware/propagator/middlewarepropagation_test.go
actor/middleware/protozip/inbound_middleware.go
actor/middleware/protozip/outbound_middleware.go
actor/middleware/protozip/outbound_middleware_test.go
actor/metrics.go
actor/metrics_test.go
actor/future_metrics_test.go
metrics/metrics.go
metrics/actor_metrics.go
remote/metrics/remote_metrics.go
remote/metrics/remote_metrics_test.go
remote/tests/remote_metrics_test.go
cluster/metrics/cluster_metrics.go
cluster/metrics/cluster_metrics_test.go
log/log.go
ctxext/extensions.go
ctxext/extensions_test.go
extensions/extensions.go
internal/core/debug.go
```

Context-only reads included `actor/future.go`, `actor/actor_context.go`,
`actor/root_context.go`, `actor/message.go`, `go.mod`, `Makefile`, `make.cmd`,
`internal/quality/main.go`, the receive-stats API in
`testkit/testmailboxstats.go` and the existing compliance audit plan/rules.
Naming review stayed within this surface and adjacent actor/remote/cluster
integration context and the remote test's testkit helper. No whole-repository
naming cleanup was performed; testkit implementation ownership remains fk63.
Exported comments on touched APIs describe ownership and
duplicate registration. There were no retained lint failures to diagnose.

## CPU, allocation, retention and lifecycle findings

| Surface | Observed source facts | Assessment and action |
| --- | --- | --- |
| Metrics registry | Register locked writes to knownMetrics, but Get read the same Go map without synchronization. Actor/future instrumentation uses Get repeatedly. Duplicate registration logged while holding the write lock. | Repaired with the existing standard-library design: RWMutex protects both operations; logging follows unlock. Reads incur synchronization cost but remain constant work with no new per-lookup collection or cache. This is a correctness repair, not a measured speedup. Read contention is a profiling lead. Default Instruments identity, nil values, first registration and unknown-key nil behavior are preserved. |
| Disabled actor metrics | NewMetrics returns an empty disabled extension when config disables metrics or the provider is nil. Runtime configuration guards skip instrument lookup/recording. | No new instruments or attributes on the disabled path. Retain the documented process-global provider change on enabled NewMetrics; silently making providers per-system would change compatibility. |
| Enabled actor/future metrics | Instrument construction is startup work. SystemLabels creates address/id attributes; CommonLabels adds formatted actor type. Receive duration and mailbox length use histograms; lifecycle/deadletter/future counters describe operational outcomes. Future completion records metrics before marking the future done and waking Result. | Repeated labels/type formatting and SDK attribute options can allocate; exact allocation/CPU cost is unmeasured. Metric names, descriptions, units and outcomes are unchanged. Remove the timeout test's sleep: Result already supplies completion evidence. Collect actor metrics after StopFuture instead of after an in-handler readiness signal alone. |
| Receive tracing | Both APIs extract parent headers, create spans, store active state by PID pointer, invoke downstream and defer finish/removal. Stopping creates a handler span and retains a stopping span until Stopped; panic unwinding removes/finishes it. Started consumes and clears its inherited parent span. | Existing cleanup was already present; do not claim a new production leak repair. The new tests exercise actual normal/panicking handler execution, exported/finished span identity, stopping-handler parent links and per-PID cleanup. PID object keys preserve isolation for equal address/ID in different actor systems. |
| Tracing CPU and memory | Extraction, tracer lookup, span start/end, sync.Map access, type/name formatting, attributes/tags and debug arguments occur per receive. Senders look up the active span and inject headers. Spawn clones Props only when capturing a parent span; propagation clones configured Props and has an empty fast path. | With middleware absent these paths are absent. A no-op/nonrecording tracer still pays middleware/map/formatting costs. IsRecording guards and debug Enabled guards are profiling candidates, not demonstrated regressions; no speculative cross-API abstraction or cache was added. SDK sampling/export policy owns further retention. |
| Trace cardinality and propagation | ActorPID identifies individual actors, ActorType/MessageType identify types; spawn records SpawnPID. Active/stopping maps retain PID/span references until cleanup. GetActiveSpan creates an untracked fallback span when no active one exists. | Per-actor IDs are high cardinality; avoid turning them into metric dimensions. Type strings scale with application types. Added explicit API comments that callers end/finish fallback spans, while active spans remain middleware-owned. Changing the nonnil fallback contract was deliberately avoided. No new spans or telemetry dimensions were added. |
| Remote instruments | Counters describe spawn, serialization/deserialization and connect/disconnect events; network-write histogram has seconds as its unit. Construction errors log once per failed instrument construction. | Meaningful diagnostic signals, not vanity metrics. Integration assertions cover system ID/address, message type, destination and kind. Churn in addresses/IDs/kinds/types can increase series cardinality. Transport timing/batching and disabled-write timestamp costs belong to fk53; no transport edits here. |
| Cluster instruments | Histograms describe spawn, request and PID resolution in seconds; retry counter describes failed-request retries. Gauge callbacks snapshot a single locked int64 and release the lock before Observe. | Collection does bounded work per callback. The meter owns callbacks retaining small gauge objects; there is no unregister handle here. Provider lifetime and repeated construction on the same global meter need lifecycle testing before asserting a leak or changing public lifecycle. Current constructor test only checks gauge initialization, not SDK collection semantics. No proven callback leak is claimed. |
| Logging | Tracing emits several debug records per message and spawn, with eagerly constructed slog arguments. The opt-in middleware.Logger emits each message at Info. Error logs describe construction/registration failures. log/log.go has commented helpers only; tracing logger.go files are empty packages. | Debug-disabled handlers suppress emission but not argument evaluation. Per-message Info logging is useful for targeted diagnostics and can be excessive at production message rates; opt in selectively and configure filtering at the handler. Payload attributes can retain large values in an asynchronous handler. Do not silently downgrade an explicitly selected logging middleware or add success logs. |
| protozip | Inbound file is package documentation. Outbound ZipkinTracer copies trace-id/span-id headers and uses a demonstration child-id value. | No codec/compression exists in this surface. Compression ratio, buffer reuse and codec CPU are inapplicable; this is not a production tracing-ID generator. Tests retain nil-header/envelope forwarding coverage. |
| Context extensions | Small slice initially holds three entries; Set grows to twice the required ID range and copies retained references. Get bounds-checks. Parent-span extensions clear their span field after use. | Constant-time reads; occasional linear growth work. Retained capacity differs from retained payload. Actor-context serialization owns access. Very sparse IDs consume memory proportional to maximum ID; no unbounded cache was introduced. Existing growth/invalid-ID behavior coverage remains. |
| System extensions | A fixed 100-entry slice indexes globally allocated int32 IDs; Register/Get have no bounds protection or synchronization. | Source-backed ceiling: ID 100 or above can panic; ID allocation is process-wide even across systems. Retention follows the system registry lifetime. Safe dynamic growth needs a concurrency contract because lookups occur on running actor paths while remote/cluster extensions register. Deferred as an explicit follow-up rather than adding hot-path locks or unsafe resizing during this bounded registry repair. No claim that all extension counts are safe. |
| Debug helper | IdentifyPanic uses a fixed 16-PC stack array, runtime frame lookup and string formatting. | Bounded scan on panic diagnostics; formatting/runtime lookup costs are off the successful message path. The depth limit can omit deeper frames; no allocation-free claim or stack-walking rewrite is warranted. |

## Test value and coverage

- `metrics/metrics_test.go` uses a start barrier and joins concurrent public
  Register/Get operations; it checks instance identity, duplicate/unknown/nil
  behavior without asserting lock internals or wall-clock speed.
- Both new `receivermiddleware_test.go` files run the real middleware
  synchronously for normal/panicking message, Stopping and Stopped paths. The
  context supplies only actor/PID/logger data; it does not simulate tracing.
- Removed asynchronous panic-stop blocks and global map-length polling from
  both tracing suites: an initially empty map could pass before the handler ran,
  and global totals do not identify the actor under test. Synchronous lifecycle
  tests replace panic coverage; existing shared-Props/parent-link and
  multi-system/restart integration scenarios remain, with per-actor cleanup
  checks after StopFuture. No behavior scenario was dropped without an owner.
- Future tests retain ManualReader assertions for successful, deadletter and
  timeout outcomes. Removed the post-Result 100ms sleep because completion
  already includes instrumentation. A shared test helper restores the global
  provider and shuts down its reader/provider to avoid cross-test state leaks.
- Actor metrics tests now wait for stop completion before collection, after
  their actual receive/restart signal. Existing deadletter and intentional
  global-provider tests remain. Remote integration uses mailbox processing
  evidence and shutdown before collection; it needs working loopback networking.
- Propagator tests retain downstream invocation, exact amplification counts,
  shared Props non-mutation and empty-path delivery. Remote/cluster constructor
  tests are smoke coverage only; this report does not treat them as measurement
  or callback-lifecycle proof.
- A bounded search found no benchmarks in the scoped middleware, metrics,
  extension or support packages. Existing actor/runtime benchmarks are reusable
  workloads for a separately authorized profiling exercise, not measurements
  produced by this audit. Enabled/no-op tracing allocation cost, high-cardinality
  SDK retention, extension-count stress and provider/gauge disposal remain gaps.
- Native QuickDup inspected 21 production Go files in `actor/middleware` and
  `metrics` on the dirty candidate (base above). Its leading families are the
  existing OpenTelemetry/OpenTracing spawn and span-state adapters. They remain
  separate because the SDK types and lifecycle methods differ; introducing a
  shared abstraction is not needed for this repair. Test duplication is outside
  that scanner's coverage. Repeated actor metric provider setup was consolidated.

## Architecture, verification and remaining boundaries

### System-extension follow-up (fk688)

The system-extension ceiling recorded above is repaired by fk688. The registry
now uses an RWMutex-protected map keyed by the unchanged process-wide ID.
Storage follows registered entries rather than the largest allocated ID; Get
returns nil for absent IDs and Register replaces the instance at an existing ID.
ExtensionID callbacks run before locking. Registry lifetime still owns retention;
no cache, lifecycle hook, or new dependency is introduced. Map operations and
read locking replace direct slice indexing, so CPU, allocation and contention
costs remain unmeasured; no speedup or global performance guarantee is claimed.

The new extensions package tests protect generated IDs beyond 99, identity,
replacement, absent IDs, isolation, concurrent access and callback reentry.
The package is also included in the native quality runner's race pass. These
checks have not run in the Build agent session; ordinary native run-quality
owns lint, service setup and test execution. No new ADR is needed for this
internal storage and synchronization repair with unchanged public signatures.

### Original audit boundaries

No C4 update or ADR is needed: the repair changes internal synchronization and
test observations, retaining the existing actor/middleware/SDK boundaries,
public signatures, telemetry schema and global-provider behavior. The durable
prevention rule is `docs/rules/instrumentation-lifetimes.md`.

The current checkout has `make.cmd` and Makefile quality delegating to
`internal/quality`; the Investigation claim that they were absent is superseded
by source inspection. That runner owns short root-module tests with vet, not
standalone lint, race mode, benchmarks or complete service-dependent execution.
The legacy test/lint filters exclude persistence and scheduler; fk63 owns this
harness coverage gap. No extra recipe, local verification run or passing lint/
full-suite receipt is invented. Native run-quality targeting review is the
delivery handoff. Consul-dependent cluster tests need a local agent; loopback,
Consul and other service results remain unknown until verifier evidence exists.

CPU and memory were explicitly assessed, and no new cache, instrumentation
dimension or dispatch mechanism was introduced. The lock adds necessary
synchronization to enabled metrics lookups; its quantitative cost remains
unmeasured. Consequently the no-core-degradation requirement has a bounded
source assessment and pending behavioral quality, not a numerical or global
performance assurance. Remaining follow-ups must preserve telemetry/provider
compatibility and respect fk50's neighboring ownership assignments.
