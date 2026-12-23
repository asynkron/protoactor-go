# Routing performance audit (fk57)

Requirement: fk49 / Performance / manual/fk49, via fk50. Labels: `compliance`,
`t.routing`. Scope: `router/` only. Core changes require CPU and memory
investigation and must avoid performance degradation. This is a source-backed
assessment, not a measured throughput, allocation or global no-degradation claim.

## Inspected surface

Production: `broadcast_router.go`, `random_router.go`, `roundrobin_router.go`,
`consistent_hash_router.go`, `config.go`, `process.go`, `routeractor_group.go`,
`routeractor_pool.go`, `router.go`, `messages.go`, `routercontracts.proto`.
The protocol and generated `routercontracts.pb.go` need no change: termination
uses the existing actor protocol. Neighboring runtime implementations and the
hashring dependency are outside this repair's ownership.

Coverage inspected: `router_safety_test.go`, `roundrobin_group_test.go`,
`routeractor_group_test.go`, `process_test.go`, the former
`broadcast_router_test.go` and `consistent_hash_router_test.go`. Gate configuration
was checked in the root `Makefile`, `make.cmd` and `internal/quality/main.go`.

## CPU and allocation assessment

Let N be the published member count and H the envelope header count. These are
source-level work estimates; compiler escape behavior, allocator costs and actual
contention have not been measured.

| Surface | Message path | Membership and memory costs |
| --- | --- | --- |
| Random | Atomic snapshot load, random index, PID lookup and one send; no membership clone on selection. | `GetRoutees` and `SetRoutees` clone PID sets. Changes therefore copy membership rather than mutate the published set. |
| Round-robin | Atomic counter increment, modulo and PID lookup, then one send. Concurrent callers share the counter; cache contention is a measurement hypothesis. | Same cloned membership snapshots as random. The counter continues through changes; a stable set retains cyclic selection. |
| Broadcast | One send per member: O(N) fanout. With multiple recipients each envelope is cloned, and nonempty headers are copied: O(N*H) header work. One-member routing forwards directly. | Header isolation intentionally costs allocations. Payload objects are shared, not deep-copied; callers must not infer payload isolation. Membership snapshots are cloned on reads/updates. |
| Consistent hash | Unwrap envelope, obtain `Hasher.Hash`, load a container, delegate key lookup to `hashring.GetNode`, map node to PID and send the original envelope. | Updates build node-name strings (`Address + "@" + Id`), a node slice, map and new ring. `GetRoutees` reconstructs a PID set from the map. Ring construction/lookup and message-defined `Hash` add dependency costs not quantified here; selection does not rebuild the ring. |

The proxy in `process.go` dispatches ordinary messages directly through `State`,
avoiding a management-actor mailbox hop. Management requests retain the original
envelope and sender. Atomic publication lets in-flight sends retain an older
snapshot/container while updates publish a replacement. Old objects become
collectible after their readers release them; this is not a delivery-drain fence.
Repeated membership queries also allocate a response PID slice, beyond the state's
membership copy. Churn can produce transient overlapping snapshots and rings.

## Lifecycle finding and repair

`GroupRouter.OnStarted` watches initial external routees; `AddRoutee` watches new
ones. The group management actor previously ignored `actor.Terminated`, leaving
dead members in selection snapshots and `GetRoutees`. The repair removes the
notified PID from a copied set and publishes it only when removal succeeds,
matching pool retirement. Unknown and duplicate notifications leave membership
unchanged. This adds work on termination, including the existing state read/copy
cost, and no new work on the ordinary message path. It corrects stale membership
without changing selection algorithms, key identity, or delivery guarantees.

The initial `GroupRouter.Routees` configuration can still retain initial PID
references for the config/Props lifetime even after the active snapshot retires
them; removal does not imply erasure of every configuration reference. PID values
are references, not proof that the actor runtime remains alive. Configuration
reuse semantics are unchanged.

Pool startup spawns N child actors; group startup watches N external actors.
Startup waits for the management actor's Started hook before returning the proxy.
Groups unwatch on explicit removal and never poison or stop external members.
Pools unwatch, publish removal, sleep for one millisecond, then send PoisonPill.
That existing sleep blocks the management actor and is only best effort: it cannot
join concurrent snapshot readers or guarantee lossless delivery. It is retained
to preserve pool removal semantics; removing it or providing draining requires a
separate explicit delivery contract and evidence.

The proxy keeps watchers under a mutex, copies them before stop notifications,
and notifies its parent separately. Stop/Poison use an atomic stopping guard,
join management-actor stop/poison, remove the proxy from the registry and notify
watchers. Pool children follow actor child lifecycle; group members remain
externally owned. The proxy's watcher set is not explicitly cleared on stop;
its references live as long as that proxy remains referenced. No new resource,
goroutine or synchronization primitive is introduced by this repair.

## Instrumentation and architecture

No local tracing spans or metrics are introduced by these routing strategies.
Adding a span or log per fanout recipient would add hot-path cost and volume.
Existing actor/runtime instrumentation and cross-cutting telemetry review remain
with the fk50 instrumentation/support owner. Useful future measurements are
selection throughput and allocations, membership rebuild cost by N, and broadcast
cost by N/H; new production counters are not necessary for this repair.

Consistent-hash routing currently logs each invalid non-Hasher message, failed
node lookup (including an empty ring), or unresolved node/sender. These aid misuse
diagnosis but can become excessive under sustained invalid traffic or an empty
group; they also format message/key values. There is no local suppression. Valid
resolved sends do not log. A configurable diagnostic/logging policy belongs with
the instrumentation owner; this audit records the risk without introducing a
new logging abstraction or silently changing diagnostic behavior.

No C4 view update or new ADR is needed: the repair restores the existing watched
membership lifecycle within the routing component. Responsibilities, protocols,
component boundaries, ownership and architectural decisions remain unchanged.

## Behavior coverage and removed tests

`group_lifecycle_test.go` exercises all four public group constructors and the
proxy's system-message path. It covers initial and dynamically added members,
termination retirement, repeated/unknown notifications, membership responses,
subsequent selection, explicit removal and external actors surviving group stop.
An explicit queued termination notification followed by a membership request is
the processing barrier; StopFuture alone does not join the watcher's mailbox.
Request deadlines bound hangs and do not assert routing speed. Tests use actual
actors/state, with no private update-call counts, sleeps or retries.

Deleted the skipped consistent-hash `TestConcurrency` and its exclusive helpers:
it demanded unsupported lossless delivery during removal, used sleeps/shared
mutable messages, and ran no coverage while skipped. Deleted
`TestBroadcastRouterThreadSafe`: it slept between operations, asserted no delivery
contract and leaked its named actors. Its shared test system moved to
`common_test.go`. `TestRouter_ConcurrentRoutingAndRouteeUpdates` retains bounded
concurrent update/send exercise across all four strategies (useful under the race
detector, not proof of losslessness). `TestBroadcastRouter_ClonesMessageEnvelopeHeaders`
retains actual envelope/header isolation coverage. Round-robin group tests retain
stable cycles and membership changes; safety tests retain empty membership and
sender-middleware behavior. Existing mock-based management tests remain unchanged;
the new lifecycle test proves behavior through real actor boundaries instead of
duplicating their call expectations.

A live bounded QuickDup scan of `router/` production Go (10 files, generated
protobuf and tests excluded) identified existing snapshot accessor duplication,
Stop/Poison similarity and shared management broadcast code. These remain
intentional here: introducing a shared state/lifecycle abstraction is unnecessary
for retirement and risks coupling distinct ownership semantics. The new test
uses one strategy table; removed stress fixtures reduce redundant test machinery.

## Limits and native verification handoff

No router benchmark declarations were found in the bounded router test scan.
Missing benchmarks include bare versus enveloped selection, parallel counter/RNG
contention, varying member counts, hash key distributions, hash rebuild churn,
broadcast header sizes and shutdown under load. These are evidence gaps, not
measured regressions. No throughput/latency/allocation figures or global
no-core-degradation guarantee are asserted. The repair preserves the fast path
and immutable-publication pattern by inspection; runtime effects remain for
native quality and future profiling.

Tests, lint, typechecks and quality were not run in the agent session. Ordinary
native `run-quality` targeting review is requested after commit. Contrary to the
earlier investigation note, this checkout has `make.cmd` and `Makefile` quality
entry points. The existing quality owner runs root-module short tests with vet;
it does not itself run the separate revive-based `make lint` target, the race
detector, benchmarks, or nested-module suites. No extra recipe is invented here.
Repository Consul-dependent tests require a dev agent; availability and execution
are unverified in this session. Native failures or service skips must be reported
from the verifier's retained evidence, not inferred as passing.

Native verification of candidate `fe648e03` subsequently reported 350 passed,
one failed and two skipped; the named failure was
`actor.TestActorContext_Forward`. The retained log omitted assertion details and
reported 293 dropped output lines, so its exact failing assertion is unknown.
Source inspection found a three-millisecond request expiry and uncollected actors
in that case. The bounded verification repair replaces its timing-dependent
request with explicit reply completion through real actors, checks forwarded
message/sender/header preservation, and joins actor cleanup. The test runner
bounds hangs; no forwarding latency threshold, retry or quarantine is added.
No actor runtime implementation changes are included. This repairs the concrete
failing test under the test-value policy without expanding the routing audit.
The refreshed candidate still requires ordinary native quality; these retained
counts are not a pass for the repaired commit. Baseline status and service
availability were not established by that run's retained evidence.
