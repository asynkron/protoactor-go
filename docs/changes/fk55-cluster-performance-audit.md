# Cluster membership, gossip, consensus and provider performance audit

Task: fk55. Requirement: installed template **fk49 / Performance / manual/fk49**,
triggered by fk50. Required task labels are `compliance` and `t:cluster` (present
in the task record). Source reviewed from task base
`cde86f33a3c996aa13d6e5021dd5bd667d0b22a4` and this change.

This is a bounded source audit and repair, not a measured framework performance
certification. No CPU profile, allocation measurement, benchmark, test, lint,
typecheck or live-service run was executed by Build. Canonical verification is
requested separately through Faktorial's native `run-quality` owner.

## Exact inspected scope

The following paths are relative to the repository root. Tests were inspected
for their contracts and synchronization, not executed. The generated gossip
file was inspected for its generation provenance and schema-facing declarations;
its generated implementation was not independently audited or regenerated.

Core files under `cluster/`:

- `cluster_provider.go`, `consensus.go`, `consensus_check_builder.go`,
  `consensus_checks.go`.
- `gossip.go`, `gossip.proto`, `gossip.pb.go`, `gossip_actor.go`,
  `gossip_state_management.go`, `gossiper.go`, `gossip_consensus_test.go`.
- `informer.go`, `informer_test.go`, `key_value_store.go`.
- `member.go`, `members.go`, `member_list.go`, `member_list_test.go`,
  `member_state_delta.go`, `member_status.go`, `member_status_events.go`,
  `member_strategy.go`, `membership_recovery_test.go`.
- `rendezvous.go`, `rendezvous_test.go`, `round_robin.go`.
- Added behavior coverage: `lifecycle_test.go`.

Provider files under `cluster/clusterproviders/`:

- `automanaged/automanaged.go`, `automanaged/automanaged_test.go`,
  `automanaged/member_list_broadcast_test.go`, `automanaged/node_model.go`,
  `automanaged/log.go`; added `automanaged/lifecycle_test.go`.
- `consul/consul_provider.go`, `consul/provider_actor.go`, `consul/options.go`,
  `consul/consul_provider_test.go`, `consul/log.go`; added `consul/lifecycle_test.go`.
- `etcd/etcd_provider.go`, `etcd/config.go`, `etcd/node.go`, `etcd/node_test.go`,
  `etcd/singleton.go`, `etcd/utils.go`, `etcd/log.go`,
  `etcd/etcd_provider_test.go`; added `etcd/lifecycle_test.go`.
- `k8s/k8s_provider.go`, `k8s/k8s_cluster_monitor.go`, `k8s/options.go`,
  `k8s/messages.go`, `k8s/labels.go`, `k8s/log.go`,
  `k8s/k8s_provider_test.go`, `k8s/k8s_provider_unit_test.go`.
- `test/test_provider.go`, `test/log.go`; added `test/lifecycle_test.go`.
- `zk/zk_provider.go`, `zk/zk_conn.go`, `zk/config.go`, `zk/node.go`,
  `zk/singleton.go`, `zk/utils.go`, `zk/misc_test.go`, `zk/log.go`,
  `zk/zk_provider_test.go`; added `zk/lifecycle_test.go`.

Neighboring `cluster/cluster.go`, actor dead-letter/event-stream behavior,
scheduler cancellation, and `internal/quality/main.go` were read as ownership
context only. Installed Consul watch and request APIs and etcd client interfaces
were read to select supported cancellation mechanisms. No neighboring runtime,
dependency, protocol, generated file, compliance template or other audit-owner
implementation was changed.

## CPU work and memory assessment

| Surface | Source-observed work and retained state | Disposition |
| --- | --- | --- |
| Membership/topology | `NewMemberSet` copies/sorts members, builds an ID map and hashes sorted IDs. Filtering/difference operations allocate more member sets. Per-kind joins/removals rebuild rendezvous membership. Repeated string concatenation in `TopologyHash` can copy growing prefixes. Snapshot events preserve atomic join/leave decisions. | Preserve identity, sorting, hash bytes, kind filtering and batching. Complexity and allocation sites are scaling leads, not measured regressions. Fix the member list's retained gossip subscription at stop. |
| Selection | Rendezvous filters members by kind into a temporary slice on each lookup, scans candidates and serializes use of its reusable FNV hasher. Round robin does constant selection work after obtaining members; member strategy updates rebuild the routing table. | No speculative hash/cache/algorithm replacement. Existing `Benchmark_Rendezvous_Get` covers 1, 2, 3, 5, 10, 100, 1000 and 2000 members; it was not run. |
| Gossip merge | `mergeState` copies the top-level member map and scans incoming keys, rejects non-newer sequence numbers and allocates update records. Member/value pointers remain shared; this is not a deep immutable snapshot. Local state packs values into protobuf Any. | Preserve the existing actor-owned merge/copy model and wire fields. No claim that shallow aliases are safe for arbitrary concurrent external mutation. |
| Gossip dissemination | `SendState` copies/shuffles the peer slice even with a small fanout. Delta construction visits a selected subset of member states and each selected member's keys. Payload maps, per-target/member watermarks and acknowledgement closures consume memory. Historical members and watermark keys currently have no general purge in this surface. | Repair premature offset mutation: pending watermarks now contain only this send's changes and commit monotonically on acknowledgement. Failed sends remain eligible; empty deltas report no state. Correct retries can use more traffic than the broken early-commit path. No measured throughput claim. Stop/join the gossip loop, stop its ticker and unsubscribe from topology events. |
| Consensus | Dispatch is proportional to affected registrations and the member/key work performed by each checker. The old Remove used the wrong map key and retained callbacks; replacement retained old associations. The old result setter spawned a goroutine just to write under an already-held mutex; reset did nothing. Active topology IDs were constructed but discarded. | Removal/replacement now retire the callback and only its subscriptions, preserving shared keys. Removal visits that registration's keys instead of scanning all buckets. Construction copies the key slice. Publish results synchronously and release them on loss of consensus. Topology changes update active IDs and reevaluate all checks once, adding necessary work proportional to live checks rather than preserving incorrect stale consensus. |
| Key-value interfaces and membership metadata | Interfaces/adapters expose no polling work. Member conversion copies or aliases small metadata slices as shown in source; topology events retain member pointers. | No new storage or telemetry mechanism. No global memory-bound claim. |

The no-core-degradation requirement is assessed by preserving routing/wire
compatibility, eliminating unbounded retry spins and stale callback retention,
and making the additional correctness costs explicit. This does **not** prove
that CPU time or bytes allocated never increase for any workload. Revisit peer
shuffle/filter allocations, per-kind table rebuilds, hash construction and
historical gossip-state retention with a representative profile before changing
their algorithms. Provider reconnect/list recovery under outages also requires
service evidence before claiming any operational guarantee.

## Provider lifecycle findings and repairs

| Provider | CPU/allocation and resource ownership observations | Repair and remaining limits |
| --- | --- | --- |
| Automanaged | Each poll starts one HTTP request per configured host and decodes node models, then allocates/publishes a member snapshot. Existing transport/client limits bound connections and request duration. Sleep held the monitor-error lock; client shutdown dereferenced an absent HTTP server, and an asynchronously started server could escape early shutdown. | Context-bound requests and cancellable polling wait; shutdown joins the monitor/server and closes idle connections. Create/publish the owned listener before starting Serve and close it explicitly at shutdown. Preserve supplied Echo server closure behavior. Host fanout remains proportional to configured hosts; no worker-pool abstraction was added. |
| Consul | Member discovery uses the installed blocking watch; client discovery uses indexed health queries. Each response allocates a member snapshot. Failed registration immediately re-enqueued itself, and the watch plan had no stop owner. Partial startup did not handle Stopping. | Retain/stop/join the watch plan. Handle stop/restart in both actor states, cancel TTL/retry timers, use cancellable registration/TTL/client queries, pace retries/client polling, and attempt deregistration even after an ambiguous registration response. Watch callbacks capture root/PID/logger rather than a mutable actor context. Do not panic the process on a watch setup error. Caller-configured HTTP resources are not closed as though exclusively owned. Consul's SDK owns watch retry backoff. |
| etcd | Watches process changed nodes; leadership recomputes from a full prefix read. Keepalive retries formerly ignored their context, slept without cancellation, and blocked on a response stream. Notification receive could outlive shutdown; delete failure skipped cleanup. | One provider context cancels requests, streams and waits; join watch/keepalive/notification workers before delete. Pace stream restarts, clean up failed startup, demote singleton scheduling, and close only internally created clients. `WithEtcdClient` remains caller-owned and is documented. Client mode does not delete registrations or calculate member leadership. Lease IDs use the existing atomic field instead of racing on self metadata. Unrefreshed leases expire under the configured TTL; no claim of immediate server-side lease revocation. |
| Kubernetes | Initial/reconnect List copies pod state; each update maps/sorts pods and kinds and rebuilds a member snapshot. Registration and watch retries already use capped backoff and cancellable waits. Watch Stop was deferred but Shutdown had no completion join. | Preserve the existing SDK/list/watch/backoff mechanisms; join all watch workers on stop and clean up watches when the monitor actor stops directly. Keep caller-owned Kubernetes clients and client-mode labels intact. Mapping remains O(pods log pods), plus labels/kinds per pod. |
| ZooKeeper | Each membership refresh lists children and reads each node; sequential lease metadata and address deduplication are preserved. Recursive resync could retain abandoned one-shot watches. Notification/watch receive and retry work had no cancellation; failed Delete skipped connection Close. | Context-select receives and retry waits, join workers, synchronize registration/role/health state, and always close the owned connection. Retain the already-installed one-shot watch across a resync instead of recursively adding more watches. Client mode never runs member leadership/rejoin. Auth/startup failures close owned resources. A session-timeout fallback closes the SDK connection to interrupt synchronous requests that have no context parameter; the fallback's completion is joined. User callbacks still must return; no measured shutdown latency guarantee is asserted. |
| In-memory test | Registry mutation walks subscribers and builds member snapshots; TTL refresh is constant registry work. Stopping a ticker did not close its channel, so the worker and provider callback remained retained. Client mode never assigned its cluster pointer. | Explicit stop/completion channels join TTL work, unsubscribe provider handlers, reject use after stop, and initialize client context. Client shutdown preserves services it does not own. Snapshot subscribers under the registry lock and call them outside it; this adds O(subscribers) temporary storage and permits safe unsubscription. No TTL/expiry semantics were redesigned. |

## Instrumentation and architecture

No scoped hot path directly owns an OTel span or a documented metric instrument.
Existing logs identify topology changes, registration failures, stream failures,
leadership changes and invalid membership records. Gossip/consensus debug logs
already have level checks/throttling at their owners. No per-key/member metric,
high-cardinality label, gratuitous span or vanity counter was added.

Removed the routine Consul health-query Info line and etcd empty-watch Error
line. Pace repeated failures, suppress cancellation-as-failure logs where the
context is authoritative, and report watch termination without a goroutine
panic. ZooKeeper no longer logs every resync watch creation. Remaining per-node
ZooKeeper Info and Kubernetes full-topology Info logging are volume/cost leads
for a workload-backed instrumentation review, not measured bottlenecks here.
Cross-cutting metrics/exporter/spans and the neighboring cluster member-count
instrument remain with the fk50 instrumentation/support audit owner.

No C4 architecture-view update or ADR is needed: actor/provider boundaries,
external services, ports, registration identities, hashing, protobuf schema and
dependencies remain the same. Standard cancellation/completion fixes restore
existing ownership rather than introducing an architectural boundary or policy.
The prevention rule is recorded in `docs/rules/cluster-resource-lifecycles.md`.

## Behavior coverage and test-value decisions

- `informer_test.go` now checks removal/replacement/shared-key collisions through
  actual callback observations, acknowledges deltas explicitly, checks retry
  eligibility, out-of-order acknowledgements and independent recipients, and
  checks consensus on member join/leave with literal values. The previous
  delta-non-nil test was insufficient; the SendState wait group could hang on a
  missing synchronous callback. The assertion-free SetState case was deleted;
  GetState/ReceiveState/delta tests retain the behavior.
- `cluster/lifecycle_test.go` checks that stopped gossip no longer forwards
  topology messages, its loop has completed, and a stopped member list no longer
  consumes membership gossip. It also exercises repeated shutdown.
- Provider `lifecycle_test.go` cases use local HTTP servers or installed client
  interfaces and explicit request/watch completion signals. They cover partial
  startup, deletion failure, blocked streams, owned/borrowed client lifetime,
  client-mode registration preservation, listener closure and TTL completion.
  Harness deadlines only terminate hangs; they do not assert product speed.
- Deleted Consul's sleep/stale-wait-group shutdown test and its vacuous
  multi-member test (it started the wrong provider and accepted zero entries).
  Local HTTP lifecycle coverage and the existing live single-member topology
  case remain. Live Consul multi-member discovery is still an evidence gap.
- Deleted Kubernetes' sleep/elapsed-time/private-attempt-count retry tests.
  Existing fake-client list/resync/error/relabel scenarios remain, with an
  explicit watch-stopped assertion after shutdown. Backoff scheduling remains
  source-assessed; no elapsed-time performance proof is claimed. Deleted the
  invalid same-pod multi-member fixture and duplicate start-only integration
  case. Live member coverage now expects the actor-system ID and API pod IP;
  fake two-pod resync and label-preservation cases cover actual membership data.
- Deleted duplicate initial-topology and assertion-free partition cases from
  `member_list_test.go`. Join/leave/change and kind-strategy coverage,
  `membership_recovery_test.go`, `TestGossipConsensusOnTopologyHash`, and the
  rendezvous benchmark remain. No independent asserted contract was removed
  with the empty/commented cases.

Native QuickDup over the edited provider surface returned existing shared
etcd/ZooKeeper singleton/node shapes and the similar cancellation notification
loops. These are intentionally left within independent provider packages: the
SDK types and role types differ, and a new cross-provider abstraction is not
needed for cleanup. Duplicate low-value tests were reduced. No repository-wide
duplication-cleanliness or numeric improvement claim is made.

## Verification handoff and operational limits

Build formatted Go files and checked Git whitespace/source state only. The
native verifier owns all tests/lint/quality. The current base contains
`Makefile: quality` invoking `internal/quality`, whose source selects root-module
short tests with vet enabled. This supersedes the earlier missing-quality-target
observation. There is still no `make.cmd` in the checkout; native invocation and
any Windows command-mapping failure must be diagnosed by that owner. No local
quality substitute or invented recipe was used.

Consul (normally localhost:8500), etcd (normally localhost:2379), ZooKeeper (the
legacy integration fixture uses localhost:8000), and a Kubernetes service
account/API/pod were not started, contacted or established as available by Build.
Short quality therefore cannot establish their live registration, reconnect,
lease expiry, RBAC or cross-node behavior. Benchmarks/profiles were not run.
No service test skip, lack of logs or source inspection is represented as a pass.

There were no task-specific Faktorial Runtime Notes to apply. The effective Work
Contract used the native template. Required proof-script declarations were
absent; behavioral tests belong to native quality and were not repackaged as
source-state proof scripts. Source evidence, the code and deterministic fixtures
are committed; generated run evidence and the private stage journal stay out of
Git. The native summary capability returned `configuration_error`; bounded file
reads were used, with no substitute model or daemon started.
