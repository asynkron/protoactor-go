# fk60: persistence and passivation performance audit

## Contract and evidence boundary

Requirement: installed compliance template **fk49 / Performance / manual/fk49**,
triggered by fk50. Proto.Actor is performance critical; changes to core code
require investigation of CPU and memory usage and must not introduce performance
degradation. This report addresses only `persistence/` (including `protocb/`) and
`plugin/`. The task carries the `compliance` and `go` labels.

Expected evidence is a bounded source assessment of replay/snapshot work,
allocations and retained state, batching, resource cleanup and timers, useful
instrumentation, existing coverage and service gaps, with warranted repairs and
native quality handoff. No baseline/final measurements, arbitrary speed limits,
screenshots or pre-edit receipts are required.

Source inspection began at task base
`9e0cfba1f9d1625985b497786ad860be5b029d23`. The persistence and plugin findings
from Investigation at `fd022e45e73b2fb5652b0363ab89e1523f5ac520` remained present.
Later commits had already added `make.cmd` and `internal/quality/main.go`;
Investigation's missing-quality-entry-point observation no longer applies.

The first Build handoff was rejected because the configured base advanced; no
quality result was recorded for that handoff. The refreshed native claim merged
base `ff8452ccaafb60ac4bee73f3616901a1561bf58b` into task head
`5c9b1ba5cef806ebfb4b4156fd3182b2b180077d` without changing the existing fk60
source. Follow-up source inspection also found an old-incarnation timer surviving
actor restart; the lifecycle repair and regression described below include it.

This is source evidence and authored regression coverage. Build ran formatting
and `git diff --check`, but **did not execute tests, lint, quality, benchmarks,
profiling, race detection or Couchbase operations**. The requested native
`run-quality` result and review remain pending. No runtime finding below is
presented as a measured CPU, allocation, latency or throughput result.

## Exact inspected files

| Files | Inspected responsibility |
| --- | --- |
| `persistence/in_memory_provider.go` | Shared entries, snapshots, event replay, retention and deletion |
| `persistence/persistence_provider.go` | Public provider, snapshot and event contracts |
| `persistence/plugin.go` | Mixin recovery, indices, snapshot requests and recovering state |
| `persistence/receiver.go` | Actor startup middleware and replay delivery |
| `persistence/messages.go` | Persistence lifecycle messages |
| `persistence/plugin_test.go` | Existing recovery/respawn cases; strengthened actor-boundary assertions |
| `persistence/in_memory_provider_test.go` | New shared-state, reentrant replay and retention coverage |
| `persistence/protocb/provider.go` | Connection/transcoder setup, options and shared write admission |
| `persistence/protocb/provider_state.go` | N1QL replay, snapshot lookup, writes and recovery barrier |
| `persistence/protocb/writer.go` (deleted) | Previously unused actor that spawned a goroutine per write |
| `persistence/protocb/config.go` | Async and automatic-snapshot options |
| `persistence/protocb/envelope.go` | Message-name lookup, JSON encoding/decoding and envelope fields |
| `persistence/protocb/json_transcoder.go` | JSON bucket transcoder |
| `persistence/protocb/key.go` | Actor/event/snapshot key identity |
| `persistence/protocb/provider_state_test.go` | New write admission, persisted-wire and replacement-state drain coverage |
| `plugin/plugin.go` | Startup/activity hook dispatch |
| `plugin/passivation.go` | Timer initialization, renewal, cancellation and expiration |
| `plugin/passivation_test.go` | Replaced timing test with virtual-time actor lifecycle coverage |

The named directories contain no additional protocol/generated files in the
discovered source inventory. Context-only reads included `go.mod`, `Makefile`,
`make.cmd`, `internal/quality/main.go`, actor-system/config/dead-letter/metrics
source and existing ownership rules. A bounded naming scan of
`actor`, `remote`, `cluster` and `testkit` found terse and long receiver names;
those neighboring audit owners' source was not edited. Touched names such as
`baseU`, `c`, `pp` and `p` were clarified where relevant, and exported production
declarations in touched files received comments.

## Confirmed findings and repairs

### Passivation resources and activity

Previously Cancel stopped a channel timer without waking its goroutine. Each
cancelled actor could leave a waiter. Init replaced the timer read by a closure,
and Cancel did not prevent Reset from reviving a cancelled lifecycle.

The holder now uses `time.AfterFunc`: there is no waiting goroutine during the
idle interval. A mutex serializes timer ownership and stop delivery. Init
invalidates earlier generations; Cancel marks the lifecycle done; Reset cannot
revive it. A deadline check prevents a callback already queued before renewal
from stopping the actor against the renewed deadline. A stop delivered before
Cancel takes ownership cannot be recalled.

Reset reuses the timer, with a lock and monotonic deadline calculation per
activity. Init allocates a timer/closure, and expiration runs a callback.
Compared with the old design this removes the long-lived waiter, but lock/time
costs are not measured. The middleware initializes on Started, renews on activity
and cancels on Restarting, Stopping and Stopped. Actor restart replaces the actor
without sending Stopped to the previous incarnation (`actor/actor_context.go`);
cancelling only on Stopped would leave the old instance's timer able to stop its
replacement after the replacement had renewed its own inactivity deadline.

### Couchbase async admission and replacement-state recovery

Previously async persistence incremented a WaitGroup but never dispatched the
write. Restart could wait forever. Restoring the unused actor unchanged would
have allowed unbounded goroutine fan-out. Further, GetState returns a new state
for actor replacement, so a state-local WaitGroup cannot protect replay from an
earlier incarnation's writes.

Async mode now admits one write per **shared provider** before starting its
goroutine. Completion releases the token. Restart on any state from that
provider waits on the same token, covering previously admitted work. There is
no writer mailbox, idle writer actor, rate timer or accumulated writer-goroutine
queue. Synchronous mode still calls Insert inline and retains concurrency
across independent callers; it does not allocate the async admission channel.

This intentionally bounds async concurrency to one and applies producer
backpressure. It is not batching: each accepted event/snapshot still causes one
Insert. A blocked producer retains its current envelope, and actor mailboxes
can still grow upstream. Shared-provider async users contend with a slow write;
throughput is unmeasured. Restart is a barrier for prior admitted work, not a
transaction excluding all later submissions. A stuck SDK operation can still
delay submission/recovery; no new timeout/retry policy is introduced.

### In-memory shared state, replay and retention

Previously concurrent initialization could replace another writer's entry.
The map lock did not protect event-slice or snapshot-field mutation. Missing
reads created retained empty entries, and deletion silently did nothing.

The existing provider mutex now protects initialization and entry fields.
Missing reads do not create entries. Replay captures a reference-slice view
while locked, then calls user code after unlocking. Callbacks can write,
delete or read the provider without deadlocking, and cannot change the event
membership of an active replay. Messages themselves remain shared and must be
immutable after persistence; this repair does not clone protobuf payloads.

Snapshot replacement is O(1). Append remains amortized O(1), with a provider
write lock. Replay remains O(k) callbacks but adds an O(k) reference copy and
allocation for k selected events. This is a deliberate correctness/memory
tradeoff; the lock also introduces possible contention across actor names.
An active replay retains its captured payload references until it finishes.

DeleteSnapshots clears an eligible latest snapshot. DeleteEvents copies
survivors, releasing obsolete payloads and the old array without renumbering
remaining events. Deletion is O(survivors) and may allocate. Small per-actor
metadata remains after deletion to retain the next absolute append index;
there is no actor-identity eviction contract. Snapshotting alone still does
not compact events automatically. Callers must explicitly choose safe retention
boundaries; deleting unrecovered history without a suitable snapshot loses
recoverability.

### Ordered replay, intervals and retained compatibility limits

Couchbase replay checked consecutive event indices without requesting query
order. It now includes `ORDER BY b.eventIndex ASC`. RequestPlus consistency,
key/envelope identity, snapshot selection and index validation remain intact.
Actual query plans, indexes, server sorting cost and live replay remain
unverified. Sorting may increase server work when an index cannot satisfy it.

Mixin now requests automatic snapshots only for positive intervals. Zero (the
default Couchbase configuration) and negative values disable requests instead
of reaching modulo by zero or generating surprising negative-interval requests.
Manual PersistSnapshot remains available.

The audit preserves existing recovery/index semantics: snapshot replay comes
first, events begin at the stored recovery index, Recovering is true during
snapshot/event replay, and ReplayComplete is delivered after it becomes false.
In-memory event end is exclusive; Couchbase's existing explicit end is inclusive.
Both use zero end for the open-ended path used by Mixin. This task does not
silently unify that pre-existing provider inconsistency or change append-index
requirements and persisted keys.

Couchbase DeleteEvents/DeleteSnapshots remain explicitly unsupported and panic
with descriptive messages. No retention caller exists in the inspected
persistence/plugin implementation. Introducing destructive server deletion
requires decisions about replay floors, snapshot survival and partial failure,
especially with the differing provider range behavior and a public API without
error returns. The repair therefore makes in-memory deletion effective while
retaining this explicit Couchbase limitation rather than inventing a retention
policy. Couchbase storage can grow indefinitely without an external policy.

The Couchbase provider creates a cluster/bucket but exposes no Close/disposal
contract. Query rows are closed via defer in both read methods. Removing the
writer actor eliminates that idle resource, but does not establish bucket or
cluster cleanup. Existing fatal connection/encoding/write/query handling and
missing-event logging remain: a gap returns partial replay without an error
value for Mixin to consume. Recovery completeness for corrupt/gapped data is
not established. Explicit failure/disposal APIs require a separate supported
contract; no silent key/envelope or public-interface change ships here.

## CPU, allocations and instrumentation assessment

Replay invokes one callback per event; actor delivery uses an envelope per
replayed snapshot/event and emits ReplayComplete once. Snapshot lookup reduces
replayed history only when its index is current; it does not remove old events.
The Mixin's synchronous snapshot request at configured intervals can perform
additional actor serialization work and storage I/O.

Couchbase writes format a key, look up the protobuf message name, JSON-marshal
the message into RawMessage, allocate an envelope and encode the enclosing
document through the transcoder. Reads allocate a protobuf instance through
the registry and JSON-unmarshal each event. This uses `encoding/json`, not a
new protobuf wire format. Envelope/transcoder/key code is unchanged so existing
documents retain their identity. Large payloads and full-history replay remain
allocation/CPU risk hypotheses; no payload-size workload or profile was run.
There is no application-level I/O batching or pooling in the inspected paths;
adding either without workload evidence would add mechanisms and lifetime risks.

Persistence and passivation own no spans or metrics in this surface. Calls to
the gocb SDK use that library's operation tracing; this does not prove end-to-end
actor trace propagation or collector receipt. Existing Couchbase logs report
connection/query/encoding/write errors and missing event indices, with no
success log per event or timer reset. Some use process-fatal logging, which
limits recovery but does not create hot-path success-log volume. No vanity
metrics or new per-message logging was added. Cross-cutting telemetry coverage
belongs to the fk50 instrumentation/support audit owner.

## Coverage and verification handoff

The old TestPassivation used real sleeps, registry timing and a short-mode skip.
It was replaced because scheduler timing was not an independent lifecycle
contract. New synctest cases use virtual time and actual actor stop notification
to cover renewal/expiration, cancellation, Reset after Cancel and repeated Init.
A further case triggers actual supervised actor replacement, waits for its
Started notification and renews its activity, proving the old instance's deadline
cannot stop the replacement early.
The synctest bubble also requires its owned goroutines to finish, exposing a
stranded timer waiter without global goroutine-count or GC assertions.

TestRecovery remains the existing final-state/respawn proof. Its global result
and WaitGroup were replaced by actor request/reply futures; future deadlines
only bound a hung harness. Additional actor-boundary observations cover exact
snapshot/event/completion ordering, Recovering state and disabled snapshot
requests. New in-memory tests coordinate concurrent writers, check every
submitted payload survives, exercise replay-time mutation and preserve absolute
indices through deletion. No separate private-shape snapshot was added.

New Couchbase provider-state tests replace only the external bucket operation.
They exercise real submission and transcoder paths, independently inspect
persisted JSON/key fields, block storage with channels, verify backpressure,
require replacement-state recovery to wait, and preserve synchronous completion.
They do not emulate N1QL or claim service acceptance. No benchmarks existed in
the inspected directories, and none were added as ungrounded speed gates.

The current canonical quality runner invokes root-module short tests with vet
over `./...`, including these packages. The legacy Makefile test/lint PACKAGES
filter still excludes persistence and scheduler and is not full coverage.
Native quality owns execution, service setup (including Consul where needed),
result counts and any gate failure. Request ordinary `run-quality` targeting
review; do not infer race-detector, benchmark or live Couchbase coverage from it.
No additional recipe or source-only proof script is required by this task.

A live scoped QuickDup scan found one existing query-open/close duplicate family
between Couchbase event and snapshot reads. It is intentionally retained: the
two queries have different ordering/range/result contracts, and extracting a
query/error-policy abstraction adds no value to this lifecycle repair. Tests
are excluded by that scanner, so this is not a test-duplication verdict.

## Bounded conclusion and architecture

The source establishes specific lost-work, waiter-lifetime, shared-state,
ordering and retention defects and implements bounded repairs with authored
behavior coverage. It explicitly assesses CPU work, memory and resource costs,
including new replay copies, locks and async serialization. It **does not prove
the no-core-degradation requirement at runtime** or make a global performance
guarantee. Native quality can establish its executed behavior/vet result;
workload-specific profiles, race evidence, Couchbase indexing/throughput and
service recovery/disposal behavior remain separate unexecuted evidence gaps.

No C4 architecture-view update is needed: public interfaces, process boundaries,
actor identities and the Couchbase dependency remain unchanged. Internal timer
and write ownership decisions are recorded in
`docs/adrs/0001-bounded-persistence-and-passivation-lifetimes.md`, with prevention
guidance added to `docs/rules/pointer-container-lifetimes.md`. No Faktorial
Runtime Notes section was supplied; the Windows/native-verifier execution
instructions were applied. No neighboring fk50 implementation was changed.
