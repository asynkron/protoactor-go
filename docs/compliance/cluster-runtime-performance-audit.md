# Cluster runtime performance audit (fk54)

Requirement source: installed template **fk49 / Performance / manual/fk49**,
assigned by fk50. Task labels remain `compliance` and `t:cluster`.

> Proto.Actor is heavily performance critical.
>
> Any change to the core parts of the framework, needs proper investigation regarding all relevant aspects. CPU usage, Memory usage.
>
> Core modules should never introduce performance degradations.

This is a bounded source audit and repair, based on task base
`cde86f33a3c996aa13d6e5021dd5bd667d0b22a4`. It assesses CPU work, memory,
resource ownership and existing coverage; it establishes no measured throughput,
allocation reduction or global no-regression guarantee. Tests, lint, benchmarks
and service-dependent behavior were not executed by the Build agent. Native
quality is requested after commit.

## Inspected scope

All paths below are relative to the repository root. Generated files were
reviewed for protocol fields, accessors, reflection and descriptor initialization;
this was not a byte-for-byte regeneration or an audit of protobuf internals.

| Surface | Exact files inspected |
| --- | --- |
| Lifecycle/configuration | `cluster/cluster.go`, `cluster/cluster_config_context.go`, `cluster/config.go`, `cluster/config_opts.go`, `cluster/options.go`, `cluster/kind.go` |
| Requests/cache | `cluster/context.go`, `cluster/default_context.go`, `cluster/pid_cache.go`, `cluster/pid_cache_test.go`, `cluster/cluster_test.go` |
| Identity/placement | `cluster/cluster_identity.go`, `cluster/identity_lookup.go`, `cluster/identitylookup/disthash/identity_lookup.go`, `cluster/identitylookup/disthash/manager.go`, `cluster/identitylookup/disthash/manager_test.go`, `cluster/identitylookup/disthash/placement_actor.go`, `cluster/identitylookup/disthash/log.go` |
| Grains/messages | `cluster/grain.go`, `cluster/grain_context.go`, `cluster/grain_context_test.go`, `cluster/errors.go`, `cluster/messages.go`, `cluster/types.go` |
| Protocol/documentation | `cluster/cluster.proto`, `cluster/cluster.pb.go`, `cluster/grain.proto`, `cluster/grain.pb.go`, `cluster/build.sh`, `cluster/README.MD` |

Context-only reads included `actor/throttler.go`, `actor/actor_system.go`,
`actor/config_opts.go`, `actor/root_context.go`, `actor/future.go`,
`actor/deadletter.go`, `remote/config.go`, `testkit/testprobe.go`,
`cluster/rendezvous.go`, `cluster/rendezvous_test.go`,
`cluster/metrics/cluster_metrics.go`, `Makefile`, `make.cmd`,
`internal/quality/main.go` and `docs/compliance/performance-audit-plan.md`.
New regression files are `cluster/default_context_test.go` and
`cluster/grain_test.go`. Adjacent implementations remain with their fk50 owners.

Live gopls symbol/reference reads at the task base confirmed the cache key's
four operation sites, the context producer/configuration conversion, Manager.Get
and grain defaults. An initial symbol read timed out; its retry succeeded.
The published graph was older and reported partial semantic coverage; its empty
caller lists were not treated as proof of absence of consumers.

## Repairs and cost assessment

### PID cache isolation and invalidation

The old `identity + "." + kind` key aliases `(a.b, c)` and `(a, b.c)`.
The private key now prefixes the identity's byte length before concatenating
identity and kind. Arbitrary delimiters, empty strings, Unicode and zero bytes
cannot move the boundary. The installed sharded map, public operations and
atomic conditional deletion are retained. `ClusterIdentity.AsKey()` and wire
types are unchanged; placement compatibility is not inferred from cache keys.

Key creation/hashing still scales with string size. Decimal length conversion
adds bounded work and can allocate for long lengths; this correctness tradeoff
is not claimed to be free or benchmarked. Retention remains one key/PID per
cached identity/kind pair, with no TTL or size limit. Cache correctness requires
distinct pairs to occupy distinct entries, so formerly aliased pairs now retain
their own PIDs. A new eviction policy requires workload and product decisions.

Failed request delivery now removes only the PID that failed, preserving a newer
replacement. Member removal also conditionally deletes the PID observed in its
buffered snapshot. Member eviction remains an O(cache size) snapshot/scan with
temporary storage; no second index or eviction mechanism was introduced.

### Request logging ownership

Request previously allocated a new cluster-context configuration/throttle on
every call, using constants instead of configured limits. Its failures did not
share a budget. A DefaultContext now creates one throttle from the configured
limit/period at context construction. Error events and timeout warnings share
that budget across requests; both Open and Closing permit the corresponding
event, so a limit of one allows one log. Nonpositive periods retain the actor
throttler's unlimited behavior. Each separate context owns its own budget.
Configure these values before constructing the cluster/context.

The existing actor throttle starts a one-shot timer/goroutine on its first
invocation in a period, not on construction. Reusing it avoids per-request
fragmentation; it still has asynchronous reset and no cancellation API. Its
callback can outlive a cluster until the period elapses. No actor throttler
implementation or new timer owner was added. Request debug formatting is now
behind the logger's debug-enabled check, and nil messages no longer panic during
type formatting. Error logs retain error/PID and now include identity/kind;
the aggregate suppression summary uses a structured count.

### Lookup locking

Manager.Get previously held `rdvMutex.RLock` through a five-second activation
future wait. It now releases that lock immediately after obtaining the owner
address, allowing topology writers to progress while activation is pending.
Routing computation remains protected and the activation response/error paths
are unchanged. Rendezvous member filtering/hashing costs belong to fk55.

An owner address is a routing snapshot, not a distributed lease. A response
from an old owner may still complete; a failed old owner still returns nil and
the request layer retains its retries. Subsequent lookups see the new topology.
Placement's actor-owned topology/poison behavior remains unchanged. This repair
does not establish globally exclusive activation during topology transitions
or introduce topology-version validation, ownership transfer or wire changes.

### Grain defaults

DefaultGrainCallConfig held an unsynchronized process-global pointer containing
the first cluster's sender and timeout. It now delegates to the existing
NewGrainCallOptions constructor and returns caller-owned defaults. This removes
cross-cluster configuration coupling and global retention of that sender. Calls
to this API now allocate their own configuration; ordinary DefaultContext
requests already used NewGrainCallOptions and keep that existing cost. External
callers must retain their returned configuration if they intend to reuse it;
process-global mutation is no longer shared between callers.

## Remaining source observations and evidence limits

- Request/RequestFuture allocate call options and a timeout context. Request
  allocates/waits for a future per delivery attempt. Cache misses allocate a
  ClusterIdentity; enabled metrics build attribute slices. Synchronous identity
  lookup and a full timeout for each future can extend total elapsed time beyond
  the retry-loop timeout. RetryAction is synchronous and the default quadratic
  delay is expressed in nanoseconds. Error strings, timeout/backoff policy and
  synchronous IdentityLookup signatures were preserved; no end-to-end deadline
  or speed guarantee is asserted. RequestFuture retries lookup only, then
  returns the future without Request's final duration/timeout logging.
- Placement serializes activation-map access in its mailbox and reuses an
  existing activation by placement key. New activation clones props, installs
  identity initialization, spawns an actor and stores GrainMeta. Termination
  scans the activation map linearly by PID pointer, decrements kind counts and
  broadcasts invalidation; shutdown constructs one poison future per tracked
  actor and waits for them. Pointer identity and topology-race behavior deserve
  workload/lifecycle coverage before adding an index or changing that contract.
  No measured termination hotspot was established.
- Cluster subscribes to topology changes and scans cache entries for departed
  members. Startup has a fixed one-second sleep; graceful shutdown has a
  two-second ownership-transfer sleep and calls IdentityLookup.Shutdown twice.
  Subscription lifetime and the meaning of readiness/transfer completion need
  lifecycle evidence before replacing these behaviors. Member/provider effects
  must be coordinated with fk55 rather than duplicated here.
- Kinds use atomic counts; VirtualActorCount scans kinds. GrainContext is a
  small wrapper holding context, identity and cluster references; construction
  returns a pointer. No pooling or new cache was added. StorageLookup is an
  interface in this scope, so database locking/retention cannot be established
  from it. Errors/messages hold caller-owned maps/slices and allocate wrappers
  or formatted strings where requested; no independent resource loop was found.
- Generated protocol messages retain payload bytes, repeated members/activation
  slices, maps and unknown fields. Accessors return existing fields, not copies;
  reflection/String and serialization can add runtime work. Descriptor building
  is initialized once, with lazy compression guarded by sync.Once. No generated
  file/schema was modified. Serialized payload magnitude, pooled memory and
  generator/template behavior remain unmeasured; fk62 owns grain generation.

## Instrumentation and architecture

Owned call sites record request/resolve/spawn duration, retry count, and
member/virtual-actor gauges. These are meaningful operational signals; durations
use seconds and the instrument definitions document their meaning. Requests
attribute system, kind, message type and cache/lookup source rather than raw
identity. Unbounded user kind/type cardinality is still possible. Metrics are
guarded by the existing enabled checks; no new metric was added. Final PID source
describes the last attempt rather than the whole retry history.

No span creation or trace-context propagation is owned by these request methods;
background contexts in their metrics do not establish end-to-end tracing.
Cross-cutting span propagation, gauge ordering and enabled/disabled SDK costs
remain with fk61. Request logging is now bounded as described above; per-member
topology debug formatting, info-level address summaries and placement lifecycle
logs remain. Their volume/scalability was assessed from source, not telemetry.

No C4 view update or ADR is needed: these repairs change private key encoding,
configuration ownership, logging and lock lifetime within existing components.
They introduce no component, service, protocol, placement hash, dependency or
integration boundary. Prevention guidance ships in
`docs/rules/cluster-request-ownership.md`.

## Coverage, deletions and native handoff

| Contract | Coverage retained or added (execution pending) |
| --- | --- |
| Independent cache pairs, unconditional/conditional deletion, stale replacement, member isolation | `TestPidCacheValue_PairIsolation`, `TestPidCacheValue_RemoveByMember` |
| Configured aggregate error/warning allowance, context isolation, period reset and unlimited period | `TestDefaultContextRequestLogBudget`, using testing/synctest fake time and observed JSON log records |
| Failed send preserves a concurrently replaced PID | `TestDefaultContextFailedRequestPreservesReplacement`, replacing at actual sender middleware before a real dead-letter future completes |
| Topology writer progresses before controlled activation response, subsequent routing sees update | `TestManagerTopologyProgressWhileActivationPending`, real actor/future and explicit channels |
| Per-cluster/caller grain defaults | `TestDefaultGrainCallConfigIsolation` |
| Existing request/result, unknown kind and identity initialization behavior | `TestCluster_Call`, `TestCluster_Get`, `TestPlacementActorUnknownKind`, `TestVirtualActorContextHasClusterIdentity` |

Deleted the duplicate Set/Get cache tests and folded their meaningful assertions,
Remove and RemoveByValue into pair isolation. Replaced TestManagerConcurrentAccess:
its unregistered kind never exercised a pending activation. Deleted the
DistHashManagerTestSuite: every lookup used an unregistered kind, nil was
accepted, and its NotPanics wrapper ran after Get; its sleeps/node setup and load
deadline protected no independent successful-routing contract. Unknown-kind
behavior remains covered directly. The new manager test proves the contention
contract with controlled completion; its deadline only bounds a hung harness.
Existing cluster/grain integration tests were inspected and retained.

Native QuickDup inspected current dirty cluster production sources at the task
base (73 files; generated protocols and tests excluded). Its top three of 24
families were existing etcd/ZooKeeper provider duplicates owned by fk55 and were
left unchanged. This bounded ranking does not establish duplication cleanliness.
Duplicate PID cache tests were reduced by direct test review; repeated request
retry/metrics paths remain intentionally separate pending behavioral evidence
for a useful shared owner.

The nearby `Benchmark_Rendezvous_Get` covers routing across member counts, not
cache-key cost, retry allocations, logging, activation contention or grain
contexts. It and all other benchmarks remain unexecuted. No arbitrary performance
threshold was added. The member-snapshot replacement race is source-repaired;
the tests do not claim a forced concurrent eviction interleaving.

The later base commits already supply tracked `make.cmd` and a Makefile quality
target, superseding Investigation's absence note. On Windows the native entry
point is `rtk .\make.cmd quality`. The current runner owns short root-module tests
with vet; it does not run separate revive lint, benchmarks, nested-module tests
or every full/service-dependent test. fk63 owns that harness scope. Repository
full-suite/lint instructions and Consul prerequisites remain evidence gaps unless
the native owner records them. No Consul availability/pass is claimed here.
Build performed formatting and `git diff --check` only; no tests, typechecks,
lint or canonical quality execution. Ordinary native run-quality targeting
review is the requested acceptance handoff; no custom recipe or static proof
script is required by this task.

No Faktorial Runtime Notes section was present. A bounded naming scan of
actor/remote/testkit context files and the touched cluster code led only to
cluster-local naming/comment fixes; no cross-owner naming cleanup was made.

### Native verification follow-up

Run `b9732d4e-cb3a-4986-8f09-177cbe8048ad-build-dnrpsa19d4wk-quality`
verified candidate `00f76bff744337178ad16afa650f1c8be4f1027e` against base
`cde86f33a3c996aa13d6e5021dd5bd667d0b22a4` and failed with 295 passed,
one failed and three skipped observations. The retained native log identifies
TestDefaultContextRequestLogBudget exiting its synctest root goroutine while
the last request's rearmed throttle timer was still blocked. Fake time stops
when that root exits, so the timer could no longer complete. This was a test
lifecycle defect; it is not evidence that the logging budget assertions failed
or that the whole cluster suite passed.

The test now defers a fake-clock drain through the longest configured period,
with synctest.Wait before and after it. This installs and completes all pending
one-shot timers while the root is alive, including on assertion failure. It
preserves the error/warning, isolation and period-reset assertions; it adds no
wall-clock delay, relaxed deadline, production change or test deletion.
Preparation subsequently merged base `9e0cfba1f9d1625985b497786ad860be5b029d23`
without changing the failing test or throttle source. Acceptance for the
repaired candidate remains pending ordinary native quality; no local tests,
typechecks, lint or quality were executed during this repair.
