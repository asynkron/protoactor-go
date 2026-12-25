# Cluster pubsub performance audit (fk56)

This is a historical bounded audit. Current cancellation, overlapping delivery
and disconnected-client behavior is described in the
[fk307 delivery comparison](pubsub-delivery-parity.md).

Requirement: installed template **fk49 / Performance / manual/fk49**, assigned
by fk50. Proto.Actor is performance critical; core changes require CPU and memory
assessment and must avoid performance degradation. This is a bounded source
assessment and repair report, not a measured throughput result or a global
no-degradation guarantee. The task retains `compliance` and `t:cluster` labels.

## Inspected scope

All 13 files matching the assigned patterns at base
`cde86f33a3c996aa13d6e5021dd5bd667d0b22a4` were inspected:

| Files under `cluster/` | Responsibility and observations |
| --- | --- |
| `pubsub.go` | Extension registration, member-local delivery actor startup, subscriber timeout configuration. |
| `pubsub_extensions.go` | Public subscription/publishing entry points; `SubscribeWithReceive` spawns an actor whose lifecycle remains the caller's responsibility. |
| `pubsub_producer.go` | Admission, bounded/unbounded queues, batch construction, receipts, cancellation, retry and shutdown. Repairs described below. |
| `pubsub_producer_opts.go` | Batch/queue limits, publish/idle timeouts, error decisions and logging throttle configuration. |
| `pubsub_producer_test.go` | Existing producer behavior cases and their replacement deterministic coverage. |
| `pubsub_publisher.go` | Topic initialization and publication through cluster requests; context cancellation is checked before the request. |
| `pubsub_topic.go` | Subscriber identities, persistence, topology subscription, grouping by member, forwarding and failure cleanup. |
| `pubsub_delivery.go` | Member-local subscriber requests/futures, delivery error classification and notification back to the topic. |
| `pubsub_batch.go` | Root transport serialization, shared per-batch type-name table, batch wrappers and auto-response. |
| `pubsub.proto`, `pubsub.pb.go` | Subscriber oneof, envelope bytes/type/serializer IDs, delivery statuses, requests/responses and generated descriptors. |
| `pubsub_test.proto`, `pubsub_test.pb.go` | TestMessage payload and generated descriptor/registration. |

The new `cluster/pubsub_topic_test.go` protects logging and subscription cleanup.
Neighboring queue, actor throttle, cluster request and fixture sources were read
only for context. Shared fixture implementation and other audit surfaces were
not edited. Generated files and protobuf definitions are unchanged.

## Source-backed findings and repairs

1. **Missed wakeup and stopped admission:** the producer's condition-variable
   wait inspected queue/shutdown state under a mutex, while writers and the
   shutdown broadcast mutated that state without the mutex. A notification could
   occur between predicate inspection and waiting. Bounded admission could also
   choose a writable channel after its quit channel closed, and unbounded writes
   could pass the quit check before shutdown drained the queue. Both queue modes
   now serialize admission and completion under the existing condition mutex;
   completion changes the wait predicate and broadcasts under that mutex.
   `Dispose` completes admission before cancelling/draining. The separate atomic
   wake flag, broadcast API and redundant unbounded-pop broadcast are removed.
2. **Delayed retry shutdown:** `publishBatch` used `time.Sleep`, so `Dispose`
   could wait for an entire configured delay. It now selects between a retry
   timer and producer cancellation, stops the timer on cancellation and settles
   active/pending receipts. Retry decisions, delays and attempt numbering remain
   compatible. This does not forcibly interrupt a custom publisher or callback.
3. **Initialization failure:** the loop failed admitted receipts but continued
   into an idle wait after initialization failed. It now returns after failure
   cleanup, or cancels pending work when producer cancellation ended initialization.
4. **Receipt lifecycle:** rejected admissions now cancel their derived context
   and complete their returned receipt with the admission error. Cancellation
   closes the cancellation signal before `Finished`, so observing `Finished`
   also observes cancellation state. The public comment documents when `Err`
   can be read safely.
5. **Cancellation CPU and retention:** retry filtering previously shifted both
   slices for each cancellation, potentially doing quadratic copying, and left
   references beyond shortened slice lengths. A stable linear compaction retains
   message order and clears discarded message/context references. Batch reset
   also clears receipt-context references before shortening its reusable slice.
6. **Excessive/empty failure logs:** `TopicActor.logDeliveryErrors` combined
   nonempty reports and the open logging valve with OR. Actual failures bypassed
   throttling and empty lists could emit errors. It now requires both conditions;
   empty lists do not consume a logging permit. Subscriber removal and persistence
   remain independent of whether logging is allowed.

Missing comments were supplied on handwritten exported declarations in this
surface. Misleading producer throttle comments now describe the per-producer,
one-second window, and the error-handler parameter uses `err`. No repository-wide
naming or generated-code cleanup was attempted.

## CPU, allocations and resource limits

- **Producer:** normal work is linear in admitted messages plus publication
  attempts. Each call allocates a receipt, channels and derived contexts. The
  unbounded MPSC queue additionally allocates nodes; the bounded queue reserves
  slots up front. The default queue is still unbounded: sustained overload can
  retain arbitrarily many payloads and receipts. Set `MaxQueueSize` for explicit
  admission backpressure; it limits queued requests, not queued bytes or the
  active batch. `BatchSize` bounds message count per batch, not payload size.
- **Synchronization tradeoff:** correctness now adds a mutex acquisition to each
  admission and serializes writers in both modes. Queue reads retain their
  existing native-channel/MPSC behavior. Removing redundant notifications and
  wake-flag allocations reduces some work, but the net throughput/allocation
  effect has not been measured. A contention/producer workload measurement is
  required before making any speed or no-degradation claim.
- **Batch lifetime:** fresh wrappers and envelope slices still allocate per
  batch, starting at capacity ten and growing as needed. This change does not
  pool transport objects or mutate a previously completed batch that a publisher
  might retain. Clearing discarded references bounds their lifetime to actual
  ownership; it does not cap queue growth or force garbage collection.
- **Serialization:** `PubSubBatch.Serialize` serializes every envelope and scans
  the current type-name list, costing O(B * D) comparisons for B messages and D
  distinct types (quadratic when every message has a new type). Payload byte
  buffers, envelope objects and growing slices allocate. Homogeneous batches
  have a small lookup table. No map/cache/pool is added without workload evidence.
  Auto-response delivery also builds an interface slice when unrolling messages.
- **Topic fan-out:** each publication resolves subscribers and groups them by
  address, allocating a map, member slices, subscriber lists and one delivery
  request/PID per destination member. Work grows with subscriber count and member
  count; remote serialization can repeat per destination. Virtual identity lookup
  can add cluster work. Topic acknowledgment follows forwarding to member delivery
  actors and does not prove subscriber processing.
- **Delivery:** futures are created for subscribers before results are collected.
  Futures and failure-report collections use O(S) memory for S subscribers on a
  member. Results are awaited by the member delivery actor, so a slow subscriber
  can hold that actor's processing until its request timeout. Subsequent requests
  can accumulate in neighboring actor/remote queues, outside producer admission
  limits. Auto-response likewise does not strengthen processing guarantees.
- **Subscription lifecycle:** identity keys preserve PID address/ID/request ID
  and virtual identity/kind semantics. Removing unreachable PID subscribers and
  departed-member PIDs saves a new subscriber collection; virtual identities and
  timed-out subscribers remain. Saves and loads use a background context with no
  owned cancellation/deadline. Persistence rewrites O(S) references on changes;
  a blocking store can stall the topic. The topology EventStream subscription is
  removed on `actor.Stopping`; receive timeout stops the topic actor.
- **Retry ceiling:** immediate retries can consume CPU indefinitely under a
  persistent failure policy. Delay/stop/continue remain caller policy. Individual
  message cancellation during a retry delay is processed on the next attempt;
  producer shutdown interrupts that delay. Default publisher contexts only guard
  request entry, so in-flight requests may last until their cluster timeout.
  Arbitrary custom publishers/error callbacks must cooperate with cancellation
  or return for `Dispose` to finish.
- **Transport trust ceiling:** deserialization still assumes valid envelope type
  indices, nonnil wrapper payloads and protobuf serializer output. Malformed input
  can panic. Payload validation/hardening deserves a separate transport contract
  review with fk53; no wire format or error-contract redesign is included here.

These observations assess the no-core-degradation requirement explicitly but
cannot certify it from source alone. No benchmark, profile, allocation, retained
heap, race detector or service execution result is claimed by this report.

## Instrumentation and architecture

This surface owns throttled producer/topic/member-delivery diagnostics and debug
subscription/load/save logs. The confirmed topic throttle bypass is repaired;
logging now avoids building subscriber strings when suppressed. Existing logging
includes topic and subscriber identities and can have high-volume debug output.
Log policy/cardinality across actor, cluster requests and remote delivery belongs
to fk61. No pubsub-specific spans or documented metrics are declared in these
files. Queue depth/residence, publication retries and subscriber delivery failures
could be meaningful only with defined units, ownership and bounded attributes;
no vanity telemetry or unsupported instrumentation guarantee is added.

No C4 view update or ADR is needed: the same public producer, topic, member
delivery actors, persistence and transport boundaries remain. Synchronization,
cancellation and diagnostics are corrected inside their existing owners.
The prevention rule is recorded in
[`../rules/pubsub-producer-lifecycle.md`](../rules/pubsub-producer-lifecycle.md).
The task has no `Faktorial Runtime Notes` section to apply.

## Behavior coverage and verification handoff

Producer cases now use controlled initialization/publisher signals and Go 1.26
`testing/synctest` quiescence. They cover both queue modes: ordered batching and
configured size, idle wakeup, stopped admission, immediate/delayed retry shutdown,
pending receipts, fail/continue decisions, retry attempt numbering, queued/retry
cancellation, an entirely cancelled retry followed by useful work, initialization
failure and concurrent admission/shutdown. Bounded saturation is established by
holding initialization, rather than hoping writers outrun a consumer.

Lifecycle scenarios inject a stateless closed logging valve through the existing
producer option. The default logging throttle starts an independent reset-timer
goroutine on a publishing error; retaining it inside a synctest bubble can leave
blocked work after the scenario exits. The producer's real retry timer and all
admission, shutdown and receipt assertions remain exercised. Logging output and
throttling are protected separately by the topic case below.

The topic case invokes `TopicActor.Receive` with an actual slog JSON handler and
a recording store. It checks empty/open/closed logging behavior, useful failure
identity output and persisted unreachable-PID removal while preserving virtual
identities and timeout subscribers. The context adapter only provides message,
logger and response operations; it does not implement subscription or log policy.

The old sleep helpers, scheduler-dependent saturation/cancellation cases and
unsynchronized optional-failure publisher were replaced by these owner-boundary
cases. The 10,000-message batching case becomes a small controlled batch/order
case with the same meaningful contract. The empty
`TestCanHandlePublishTimeouts` was deleted because it asserted nothing; no existing
timeout proof is lost, and transport timeout integration remains a coverage gap.
No private queue layout/call-count, elapsed-speed, or source-shape assertions are
introduced.

A live native QuickDup scan of `cluster` inspected 73 production Go files and
returned three top families in etcd/ZooKeeper provider code, outside this task.
That bounded ranking is not proof of duplication absence in pubsub. The bounded
and unbounded queue lifecycle methods remain intentionally parallel around their
different storage primitives; no new shared queue abstraction is introduced.

Context coverage retained without edits:

- `cluster/cluster_test_tool/pubsub_default_registration_test.go` actively checks
  default-topic subscription and delivery to 20 subscribers. This is executable
  coverage in source, not a claim that it passed in this run.
- `cluster/cluster_test_tool/pubsub_test.go` and `pubsub_member_test.go` contain
  commented scenarios and provide no executed coverage. Shared fixture repair and
  multi-member lifecycle/timeout exercises remain with fk63/fk50 coordination.
- `remote/serializer_test.go` protects generic serializer behavior. No dedicated
  mixed-type pubsub transport round-trip, malformed-input or pubsub benchmark case
  was found in the bounded test search. Protocol field numbers, type-name index
  semantics, generated descriptors and subscriber identities remain unchanged.

Only formatting and `git diff --check` are run by Build. Tests, lint, typechecks,
quality and service setup belong to Faktorial's native verifier. Request ordinary
`run-quality` targeting review after committing. The canonical gate currently
uses short root-module tests with vet; it does not itself establish full
service-dependent testing, lint, or benchmarks (see the fk50 audit assignment
plan). Native ownership does not turn these gaps into passed evidence. Consul
availability and full service-suite results remain unknown; no extra recipe,
timing threshold, pre-edit receipt or screenshot is required.

Native verification run
`0b1de638-70bc-4fc9-9d02-0e5c169ca174-build-dnrq7kru0t58-quality` failed on
candidate `2b467fb7bd40eceaacc3e6ef3cde75be7b118385` in
`TestProducerShutdownCancelsRetriesAndPendingMessages/delayed/unbounded`.
The retained stack shows the default logging-throttle goroutine waiting on its
ticker inside the bubble; retained command output dropped some lines and did not
produce complete test counts. The stateless test valve addresses that timer
lifetime without changing production throttle behavior or weakening the lifecycle
contract. The repaired candidate still requires ordinary native quality; no local
test execution or passing rerun is claimed here.
