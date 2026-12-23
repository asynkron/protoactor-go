# Bound persistence writes and passivation lifetimes

Status: accepted for fk60 implementation; native quality and review pending.

## Context

The fk49 / Performance / manual/fk49 audit found that passivation cancellation
stopped a timer but stranded its waiting goroutine, while reinitialization let
an old closure observe a replacement timer. Couchbase async persistence added
to a state-local WaitGroup without dispatching writes. The unused writer actor
would have spawned unbounded concurrent writes if reconnected unchanged.
Actor replacement also obtains a new persistence state, so a state-local drain
cannot protect recovery from an earlier incarnation's pending writes.

## Decision

Use a standard-library AfterFunc timer with a holder mutex, lifecycle generation
and renewed deadline. Cancellation and reinitialization invalidate earlier
callbacks; timer delivery is serialized with these operations. There is no
goroutine waiting throughout an actor's inactivity interval. Reset reuses the
timer, and an already queued callback observes a renewed deadline before stopping
the actor. A stop delivered before Cancel cannot be recalled.

Cancel the old holder on Restarting as well as Stopping/Stopped. Actor replacement
creates a new holder without sending Stopped to the previous actor incarnation,
so generation guards within a single holder cannot replace this lifecycle hook.

For Couchbase async mode, use one provider-owned admission token. Acquire it
before spawning the write goroutine and release it on completion. Restart
acquires and releases that same token, including when called on a replacement
state. Delete the unused writer actor rather than maintaining a second mailbox
and idle lifecycle. Keep synchronous mode synchronous and preserve its
concurrency across independent callers.

Guard the in-memory map and entry fields with the existing provider mutex.
Copy the requested event references while locked, then release the lock before
calling user code. Preserve append order and absolute indices when deleting
retained events. Persisted messages remain immutable by caller contract; replay
does not deep-clone protobuf payloads.

## Consequences

Async submissions apply backpressure while a write is in flight; this is not
batching or a throughput claim. One slow bucket operation delays other async
users of that provider. Callers blocked at submission can still retain their
current envelope and actor mailbox; no total application-memory bound is claimed.
Restart is a barrier for previously admitted work, not a transaction that stops
other actors from submitting later work during recovery.

In-memory replay adds one O(replayed events) reference-slice allocation and holds
the provider read lock while copying. This buys a stable view under reentrant
callbacks and concurrent writers, at the cost of copy work and possible
cross-actor contention. Deletion copies survivors to release both obsolete
payload references and the old backing array. Throughput/allocation measurements
and external Couchbase behavior remain unexecuted; no global no-degradation
guarantee follows from this design.

Public provider/plugin interfaces, Couchbase keys and envelopes remain intact.
No C4 view update is needed: the repair stays inside the existing persistence
and plugin components, with the same actor runtime and Couchbase dependency.

## Reservation provenance

- ADR: 1; filename prefix: 0001
- Project: protoactor-go; task: fk60
- Request: fk60-bounded-persistence-and-passivation-lifetimes
- Allocated: 2026-12-23T01:46:44.110741751Z
- Worker: 27ecb51c-b5d0-43aa-af39-404f5f512915
- Claim: c14b6dc2-3edc-49e7-aa10-72ce54615786
