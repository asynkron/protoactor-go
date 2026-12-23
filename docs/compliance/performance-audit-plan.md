# Performance audit assignments

Planning task: fk50. Requirement source: installed compliance template fk49,
**Performance**, source `manual/fk49`.

> Proto.Actor is heavily performance critical.
>
> Any change to the core parts of the framework, needs proper investigation regarding all relevant aspects. CPU usage, Memory usage.
>
> Core modules should never introduce performance degradations.

These ordinary audit tasks assign investigation work. They do not establish
performance results, complete the audits, or replace the installed template.

## Coverage and ownership

| Task | Audit surface | Primary scope |
| --- | --- | --- |
| fk52 | Actor execution, lifecycle, mailboxes and queues | `actor/`, `internal/queue/`; excludes middleware and the metrics files owned by fk61 |
| fk53 | Remote transport, batching and serialization | `remote/`; excludes `remote/metrics/` and `remote/tests/remote_metrics_test.go` |
| fk54 | Cluster activation, requests, identity and grains | Cluster lifecycle/configuration/context, identity lookup and placement, PID cache, kinds, grain runtime, general messages and cluster/grain protocols |
| fk55 | Membership, gossip, consensus and providers | `cluster/clusterproviders/`, membership/informer/selection, consensus, gossip and key-value state |
| fk56 | Pubsub, producers and delivery | `cluster/pubsub*.go`, `cluster/pubsub*.proto` |
| fk57 | Routing pools, groups and selection | `router/` |
| fk58 | Scheduling and cancellation | `scheduler/` |
| fk59 | Events and streams | `eventstream/`, `stream/` |
| fk60 | Persistence, recovery and passivation | `persistence/` including `protocb/`, and `plugin/` |
| fk61 | Middleware, instrumentation and support | `actor/middleware/`, actor metrics implementation/tests, `metrics/`, `remote/metrics/`, remote metrics integration test, `cluster/metrics/`, `log/`, `ctxext/`, `extensions/`, `internal/core/` |
| fk62 | Grain generation and generated runtime contract | `protobuf/protoc-gen-go-grain/` and existing generated `*_grain.pb.go` example files |
| fk63 | Test, benchmark and example harnesses | `testkit/`, `cluster/cluster_test_tool/`, `internal/quality/`, remaining `examples/`, root build/quality/benchmark scripts, module dependencies and service configuration |

Each task body specifies its bounded paths, requirement source, expected
evidence, exclusions and acceptance criteria. Directory scopes include their
tests and generated protocols unless explicitly excluded. Shared ownership is
resolved as follows:

- fk52 owns actor middleware-chain integration and the actor eventstream bridge;
  fk61 owns middleware implementations, `actor/metrics.go`,
  `actor/metrics_test.go` and `actor/future_metrics_test.go`.
- fk54 owns the cluster runtime files not assigned to membership, pubsub,
  metrics or fixture tooling, including `cluster/messages.go`,
  `cluster/cluster.proto` and `cluster/grain.proto` and their generated types.
- fk55 includes automanaged, Consul, etcd, Kubernetes, ZooKeeper and test
  providers. fk56 owns pubsub scenarios; fk63 owns shared fixture machinery.
- fk62 owns generator templates and their generated grain contract. Ordinary
  generated protocol files remain with the corresponding runtime surface.
  fk63 owns example harnesses and module setup, including benchmark workloads.
- Neighboring code can supply context; findings crossing an ownership boundary
  should be coordinated with its assigned task rather than duplicated.

## Audit expectations

Every task preserves the full Performance requirement and asks for CPU work,
allocation/retention, resource lifecycle, existing coverage and gaps, and
actionable findings or a justified bounded conclusion. Existing actor
context/spawn, PIDSet, registry, queue, eventstream and rendezvous benchmarks
should be reused where sufficient. No arbitrary timing assertions or mandatory
baseline/final artifacts are prescribed.

All tasks require meaningful documented metrics, useful non-excessive logging
and an explicit C4 impact conclusion. fk61 also covers spans and context
propagation, enabled/disabled instrumentation costs and attribute cardinality.
Available labels are `compliance` with `t:actor`, `t:remoting`, `t:cluster`,
`t.routing` or `go` as appropriate. The project currently has no
`opentelemetry`, `observability`, `tracing`, `logs` or `metrics` labels.

The audit inventory itself changes no runtime architecture, so no C4 view
update or ADR is needed. Each audit must assess the impact of its own findings
and any resulting implementation.

## Verification boundaries and exclusions

The planning checkout is `c017ca52c9e1eb538feb2b793b40499a28b01058`.
It includes `make.cmd` and a Makefile `quality` target, both delegating to
`internal/quality`. At this revision that runner executes short root-module
tests with vet; it does not itself run lint or full service-dependent tests.
The legacy Makefile test/lint package filter excludes persistence and scheduler.
fk63 must assess these gaps, including nested example modules and service
prerequisites. Do not equate any of these commands with demonstrated full
coverage. Tests, lint and quality execution belong to the native verifier.

Existing documentation, control-center records, images/resources, licenses and
repository metadata do not receive separate runtime performance audits: they
do not implement runtime execution paths. Build and CI configuration can be
consulted by fk63 when determining actual harness coverage. External services
and dependency internals are not independently audited; their framework
integration and resource lifecycles belong to the relevant surface above.

fk50 provisions and summarizes assignments only. Runtime optimization, child
audit execution, broad naming/comment cleanup and installed-template changes
are outside this planning task. No performance guarantee follows from creating
these assignments.
