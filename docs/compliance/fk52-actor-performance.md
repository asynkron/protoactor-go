# Actor execution and queue performance audit (fk52)

## Contract and conclusion

Requirement source: installed compliance template **fk49 / Performance / manual/fk49**,
triggered by fk50 ([audit assignments](performance-audit-plan.md)). Proto.Actor is performance critical; core changes require
investigation of CPU and memory usage and must avoid performance degradation.
Required task labels: `compliance`, `t:actor` (present in the task record).

Scope: `actor/`, excluding `actor/middleware/`, `actor/metrics.go`,
`actor/metrics_test.go`, and `actor/future_metrics_test.go`; plus
`internal/queue/`. The exact inspected inventory is below, including tests,
examples, protocols and generated files. Neighboring implementations are context,
not part of this repair.

Source review confirms a stale-reference defect in PIDSet storage and two
benchmark-fixture problems. This change releases obsolete PID references,
repairs the benchmark evidence, and replaces relevant scheduling assumptions
with observable completion. It preserves public signatures, address/id set
membership, borrowed Values storage, dispatch semantics and lifecycle behavior.

This is a bounded source assessment, **not a measured CPU, memory, throughput or
global no-degradation guarantee**. The baseline inspected was
`cde86f33a3c996aa13d6e5021dd5bd667d0b22a4`. Its actor/queue files had no
changes from Investigation's `fd022e45e73b2fb5652b0363ab89e1523f5ac520`.
No tests, lint, benchmarks, builds or typechecks ran in the agent session.
Expected acceptance evidence is this source-backed assessment and committed
behavioral coverage, followed by Faktorial-owned ordinary native quality.

## CPU, memory and lifecycle assessment

| Surface / source anchors | Observed work, allocation and synchronization | Disposition and evidence limits |
| --- | --- | --- |
| Dispatch: `mailbox.go` schedule/processMessages/run; `dispatcher.go`; `actor_process.go` | CAS selects one scheduled consumer. Queues and counters use atomics; system messages precede user messages. Suspension leaves user messages pending. The default dispatcher starts a goroutine per scheduling transition; throughput triggers Gosched inside the draining loop, not a hard batch-size exit. The idle/recheck CAS addresses producer arrival during drain completion. | No dispatch algorithm change. Joined multi-producer mailbox coverage checks every message's identity and per-producer order; actor integration tests cover delivery across context and supervision. Scheduling frequency and contention magnitude remain unmeasured. |
| Batches/envelopes: `mailbox.go` postUserMessage; `message_batch.go`, `message_envelope.go`, `messages.go` | Batch expansion recursively posts members and also the batch itself. Depth is capped at 32; wide batches can still create substantial work. Each member follows normal accounting/middleware. WrapEnvelope reuses existing envelopes; raw messages need a wrapper when middleware/decorators require one. Header enumeration/copy allocates. | Preserve member-plus-container behavior protected by TestActorReceivesEachMessageInAMessageBatch. Depth bounds recursion, not total work or queue growth. No new expansion/serialization layer. |
| Bounded/unbounded/priority: `bounded.go`, `unbounded.go`, `unbounded_lock_free.go`, `unbounded_priority.go`, `priority_queue.go` | Non-dropping bounded Put can block producers; dropping serializes discard/enqueue and Pop with a mutex and reports replacement for correct pending counts. Unbounded queues have no backlog cap. Priority uses eight queues; Push clamps priority and Pop scans high to low (at most eight checks). Sustained high priority can starve lower levels. | Existing bounded drop/drain and priority tests remain. No capacity, fairness, drop policy or queue dependency change. Backpressure, fairness and workload-specific memory bounds are application concerns, not proven guarantees. |
| Queue owners: `internal/queue/mpsc/mpsc.go`, `goring/queue.go` | MPSC allocates a node per Push and publishes via atomic head swap/link; a publication gap may make Pop temporarily return nil. Only one consumer may Pop/Empty. Pop clears next.val. Ring Push/Pop hold a mutex; growth doubles/copies storage under that lock. Pop/PopMany nil consumed slots; PopMany allocates its result. Ring capacity remains at its high-water mark. | No retained-payload defect found in these removal paths. MPSC direct concurrent coverage now checks FIFO payloads and emptiness. Ring tests cover wrap/repeated use and growth/FIFO; active PopMany and direct concurrent ring coverage are gaps. Allocation/lock bottlenecks are hypotheses pending representative profiling. |
| Registry/PIDs: `process_registry.go`, `pid.go`, `pidset.go` | Registry allocates 1,024 concurrent-map buckets per system; each lookup hashes the ID. Remote resolvers use copy-on-write registration and an atomic read snapshot. IDs use an atomic counter and base-64 encoding. PID.ref caches Process and invalidates dead ActorProcess caches on later access. PIDSet uses address/id keys, expected constant-time lookup and swap removal. | **Repaired:** Remove previously left the final pointer in reusable backing storage; Clear retained all old pointers. A PID can retain its cached process/mailbox/context graph. Remove now nils the vacated slot; Clear clears the live slice before reslicing. RequestId remains excluded from set identity; nil handling, surviving entries and reuse are covered. This releases the set's ownership; other references can still keep a process alive. |
| Futures/reentry: `future.go`, `actor_context.go` ReenterAfter; root/context RequestFuture | Each future registers a process and allocates a condition/mutex; nonnegative timeouts arm AfterFunc. Completion claims state under lock, stops/releases the timer, removes the registry process, detaches pipes, sends/records side effects outside the lock, broadcasts done, and drains continuations. Reentry sends a system continuation to serialize actor state access. | Preserve one-winner completion and side-effect ordering. Existing PipeTo, timeout/deadletter/success, multi-waiter, no-overwrite and continuation tests are relevant. Result/Wait does not promise that arbitrary continuation callbacks have finished. Long-lived unresolved negative-timeout futures and captured continuations intentionally retain their data until completion. |
| Spawn/stop/watch: `props.go`, `props_opts.go`, `root_context.go`, `actor_context.go`, `guardian.go` | Spawn creates context/actor/mailbox/process, registers the name, initializes, posts Started and starts middleware. Extras/decorated context, children/watchers and stash are lazy. Child stop/termination uses system messages; parents wait for children before finalizing. Final stop cancels receive timeout, removes registry ownership and notifies watchers/parent. Guardian processes are cached per strategy. | PIDSet repair benefits removed children/watchers without editing their callers. Props clone keeps append isolation. Name collisions construct actor/mailbox before registration rejects; allocation magnitude and guardian concurrency/cache lifetime remain review risks, not measured defects repaired here. Tests cover named lookup, child membership/termination, lifecycle notifications, StopFuture registry removal and clone isolation. |
| Receive timeout: `actor_context.go` timer helpers / InvokeUserMessage | Timer state is mutex-protected. Cleanly stopped timers are reused with Reset; fired/cancelled generations are invalidated. Timer callback checks stopping state and sends a generation-tagged message directly to self; the consumer revalidates it. Cancellation/stop/restart kill the timer; ordinary influencing messages stop/reset it. | Existing stale-trigger and sender-middleware isolation coverage remains. No timer changes. Reuse avoids explicit new timers on the common path; actual allocations and race execution were not measured. Timer delivery is asynchronous and its deadline is not a throughput guarantee. |
| Supervision: `strategy_*.go`, `child_restart_stats.go`, `supervision.go` | One/all-for-one use directives and time-window failure counting; all-for-one iterates children. Restart statistics append timestamps and scan history. ExponentialBackoff's current implementation uses failure-count times initialBackoff plus random noise and allocates an uncancellable AfterFunc callback. Always-restart has no retry cap. | Preserve existing retry/delay semantics. A long-lived history with sparse failures can grow/scan; delayed restart callbacks retain child/reason/supervisor until firing and can outlive a stop. These are source-backed boundedness risks; pruning or cancellation requires a separate lifecycle/concurrency design and behavioral proof. The repaired load test observes the child's second Started event, not merely a decider call. |
| Supporting context: `behavior.go`, `captured_context.go`, `deduplication_context.go`, `throttler.go`, `actor_system.go`, config/message types | Behavior pop/clear already nil function slots. Capture intentionally retains an envelope/context. Dedup uses a map plus recency list, amortized expiry on Receive, and one entry per live key; idle keys persist until another receive. Throttlers allocate a goroutine/ticker for an active period and stop the ticker after one tick. Shutdown closes the system's stopper; it is not an actor tree/exporter teardown. Generated protocol code initializes descriptors and uses lazy gzip; it is not the local mailbox dispatch loop. | No new pools, locks, caches or telemetry. TTL/key volume, failure history, unbounded backlogs and opt-in exporter lifetime are ceilings for future workload-specific work. Generated code/license and wire fields remain untouched. |

### Cost of the retention repair

Remove adds one pointer-zeroing store and remains expected O(1), with no new
allocation, timer, goroutine or synchronization. Clear now performs O(n) pointer
clearing over the live entries before retaining slice capacity. Its existing
lookup-map recreation is unchanged. Clearing memory has CPU cost; constant-time
Clear and prompt reference release cannot both be inferred from reslicing.
This deliberate cleanup follows Behavior and both queue owners' existing
reference-release pattern. Large clear-heavy workloads should use the new
BenchmarkPIDSet_ClearAndReuse (1/20/500/10,000 entries) for subsequent evaluation.
No latency limit or arbitrary speed threshold is asserted.

## Instrumentation and logging

The in-scope dispatch/queue/lifecycle implementations do not create tracing
spans. Tracing middleware under actor/middleware is explicitly excluded;
span propagation and collector/exporter acceptance belong to fk61, fk50's
instrumentation/support audit owner.

Owned metric emission in actor_context.go, future.go and deadletter.go is
conditional on metrics configuration and available instruments. Queue length,
receive duration, actor lifecycle/failure counts and future success/timeout
counts answer operational questions; no new vanity metric is warranted.
Context-only inspection of metrics/actor_metrics.go confirms instrument
descriptions and receive-duration seconds. Enabled receive metrics add time
reads, labels, message-type lookup and histogram work. MessageName caches by
reflect.Type rather than payload identity. This audit does not validate provider
isolation, all emission semantics, cardinality under dynamic types, export
delivery or the excluded metric implementation/tests.

Normal message dispatch and queue success do not log per message. Bounded queue
errors, unknown system messages and failed registrations carry useful diagnostics.
Dead letters have configurable request logging and count/interval throttling;
supervision events log at Debug, with additional developer stack output opt-in.
However deduplication_context.go Receive logs every suppressed duplicate at Info,
and EscalateFailure logs every failure at Info. These can be excessive for
duplicate/failure storms; logging sink cost and throttling policy are unmeasured.

Coordination points for fk61 (instrumentation/support): review those
high-volume sites and config.go defaultPrometheusProvider's package-global HTTP
registration, discarded ListenAndServe errors and absent retained shutdown handle.
These are existing policy/lifecycle concerns, not claims that export works or
that a leak was measured. No exporter, cross-cutting logging policy or neighboring
audit implementation is changed by this patch.

## Test and benchmark evidence repairs

- PIDSet Remove/Clear now check actual obsolete references through the existing
  borrowed Values slice, plus membership, first/middle/last removal, swap survivors,
  address/request identity and reuse. This is a deterministic ownership invariant,
  not a GC timing/finalizer test or a requirement for a new private layout.
- Deleted TestPIDSet_AddMap because it exactly repeated TestPIDSet_AddSmall.
  The latter and the expanded Remove/Clear cases retain duplicate/membership coverage.
- Replaced two million-message randomized/sleeping mailbox cases with user/system
  subcases using 100 simultaneous producers and 100 uniquely numbered messages
  each. Join senders and scheduled consumers before checking every message and
  each producer's FIFO order. Missing, duplicate, reordered or invalid payloads
  now fail assertions instead of only printing diagnostics.
- The pending-count test suspends a synchronous mailbox, checks all ten queued
  messages, resumes, and checks delivery/drain. This removes the live-consumer
  count race and trailing sleep, while protecting suspension/resumption semantics.
- Supervisor load coverage waits for restarted Started as well as message delivery;
  integer completion alone cannot prove panic handling. Actor flood/load messages
  now have distinct producer IDs so a compensating loss/duplication cannot pass.
  Existing five-second waits are hang deadlines, not product-speed assertions.
- Deleted TestActorDeadLettersAfterStop's unfiltered subscriber and sleep:
  TestDeadLetterAfterStop already checks delivery to the specific stopped PID
  synchronously, with separate Watch and deadletter-response coverage retained.
- MPSC TestQueue_PushPopOneProducer now checks sequential payloads and final
  emptiness. Removed its long commented-out randomized consistency test: it was
  not executable coverage; direct queue and mailbox concurrency coverage remains.
- benchmarkChannelPushPop now joins its consumer, matching benchmarkPushPop's
  completion boundary. Earlier measurements from the old helper would measure
  scheduling/buffer setup rather than completed work; no such measurements are
  used here.
- PIDSet benchmark PIDs are allocated in benchmark setup instead of init.
  Ordinary test execution no longer creates/retains 100,000 benchmark-only PIDs.
  Existing Add/AddRemove/mixed benchmarks remain; ClearAndReuse adds meaningful
  coverage of the changed cleanup/repopulation workload.

Relevant existing benchmarks: ActorContext_ProcessMessageNoMiddleware /
ProcessMessageWithMiddleware; ActorContext_SpawnWithMiddleware0/1/2/5;
PIDSet_Add/AddRemove/mixed; Uint64ToId/Uint64ToString2; Proto request/reply;
MPSC PushPop/ChannelPushPop with 1/2/4/8 producers. Direct process-message cases
exclude queue scheduling; spawn cases retain children and mix spawn/backlog
cost; mixed PIDSet uses random selection; request/reply includes futures/timers.
None establishes full-system CPU usage or a universal ordering of queue speeds.

Remaining coverage limits: ring PopMany lacks an active direct test; receive-timeout
reset/cancel overlap and uncancellable delayed restarts lack exhaustive lifecycle
proof; registry tests benchmark encoding rather than sharded contention. Existing
untouched tests/examples include small request timeouts, sleeps for TTL or
readiness, timing-based absence checks and incomplete actor cleanup. These are
not treated as deterministic performance evidence. This change repairs the
relevant touched tests, not the entire repository's test harness.

A bounded live QuickDup scan of this scope (tests excluded by the scanner)
returned generated protobuf pairs and the two throttle variants among its top
three families. Generated duplication is intentional; the existing throttle
variants are left unchanged to avoid unrelated callback/timer refactoring.
Mailbox test duplication was reduced by the shared user/system scenario.

## Architecture, runtime and verification

No C4 view update or new ADR is needed: the repair changes reference lifetime in
an existing container and test/benchmark evidence. Components, ports, dependencies,
protocols, dispatch ownership and public lifecycle behavior are unchanged.
The general prevention rule is recorded in
[Pointer container lifetimes](../rules/pointer-container-lifetimes.md).

Live gopls at the inspected checkout confirmed PIDSet.Remove references from
actor child/unwatch handling and remote/router consumers; those neighboring
implementations were not edited. Earlier partial published graph coverage did
not prove absence of callers. No separate Faktorial Runtime Notes section was
present. The current task's verifier ownership and Windows instructions were
applied. Labels and installed compliance/template state remain unchanged.

Faktorial owns all tests/lint/quality. Request ordinary `run-quality` targeting
review after commit; the Windows entry point is `.\make.cmd quality`.
The earlier Investigation note about a missing entry point is superseded:
both make.cmd quality and Makefile quality exist. Source inspection of
internal/quality/main.go shows the current gate runs root-module short tests
with vet=all. It does not run benchmarks, revive lint, or full service-dependent
tests. Preserve these limits in the native receipt; do not infer those passed
from a quality pass. Repository instructions require lint and all tests, and
identify local Consul for cluster/remote/persistence/scheduler integration;
service availability and full-suite/lint execution remain unverified here.
These harness coverage gaps are assigned to fk63 in the parent audit plan;
this child does not modify that owner's internal/quality or root scripts.
No custom static proof script was required by the task, and no dynamic test is
relabelled as a static proof. Formatting and git diff --check are the only
local command checks performed.

## Exact inspected inventory

Paths in the following groups are repository-relative. Source files were
reviewed for the CPU/memory/lifecycle/instrumentation concerns above; tests and
examples for coverage and its limits, not as passing execution evidence.
Generated/protocol/license entries were reviewed as support artifacts.

### Actor production, protocol and generated files

```text
actor/actor.pb.go
actor/actor.proto
actor/actor_context.go
actor/actor_process.go
actor/actor_system.go
actor/auto_respond.go
actor/behavior.go
actor/bounded.go
actor/captured_context.go
actor/child_restart_stats.go
actor/config.go
actor/config_opts.go
actor/context.go
actor/deadletter.go
actor/deduplication_context.go
actor/directive.go
actor/directive_string.go
actor/dispatcher.go
actor/doc.go
actor/eventstream_process.go
actor/future.go
actor/guardian.go
actor/mailbox.go
actor/message.go
actor/message_batch.go
actor/message_envelope.go
actor/messages.go
actor/messagetype.go
actor/middleware_chain.go
actor/pid.go
actor/pidset.go
actor/priority_queue.go
actor/process.go
actor/process_registry.go
actor/props.go
actor/props_opts.go
actor/queue.go
actor/root_context.go
actor/strategy_all_for_one.go
actor/strategy_exponential_backoff.go
actor/strategy_one_for_one.go
actor/strategy_restarting.go
actor/supervision.go
actor/supervision_event.go
actor/throttler.go
actor/unbounded.go
actor/unbounded_lock_free.go
actor/unbounded_priority.go
```

### Actor tests and examples

```text
actor/actor_context_test.go
actor/actor_example_test.go
actor/behavior_test.go
actor/behaviorlogic_test.go
actor/child_test.go
actor/common_test.go
actor/context_example_setReceiveTimeout_test.go
actor/deadletter_response_test.go
actor/deadletter_test.go
actor/deduplication_context_test.go
actor/dispatch_concurrency_test.go
actor/eventstream_process_test.go
actor/future_example_test.go
actor/future_test.go
actor/interaction_test.go
actor/lifecycle_test.go
actor/mailbox_test.go
actor/message_batch_test.go
actor/message_envelope_test.go
actor/middleware_chain_test.go
actor/pid_test.go
actor/pidset_test.go
actor/priority_queue_test.go
actor/process_registry_test.go
actor/props_test.go
actor/safety_test.go
actor/spawn_example_test.go
actor/spawn_named_example_test.go
actor/spawn_test.go
actor/stashing_test.go
actor/strategy_exponential_backoff_test.go
actor/strategy_one_for_one_test.go
actor/supervision_allforone_test.go
actor/supervision_alwaysrestart_test.go
actor/supervision_event_test.go
actor/supervision_test.go
actor/throttler_test.go
```

### Internal queues

```text
internal/queue/goring/LICENSE
internal/queue/goring/queue.go
internal/queue/goring/queue_test.go
internal/queue/mpsc/mpsc.go
internal/queue/mpsc/mpsc_test.go
```

Context-only files outside the implementation scope: AGENTS.md at the task's
frozen instruction revision, go.mod, Makefile, make.cmd,
internal/quality/main.go, metrics/actor_metrics.go, docs/compliance/performance-audit-plan.md,
docs/rules/custom-mailbox-envelopes.md. The task's excluded source/test files
were not assessed. Repository-wide naming cleanup is outside this audit;
new/touched helper names describe the producer, mailbox and completion owner.
