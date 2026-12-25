# Pub/sub delivery lifetimes

Status: accepted for implementation; native verification pending.

## Context

fk307 compares Go pub/sub with Proto.Actor .NET. A pending subscriber response
held the Go member delivery actor's mailbox. Publisher contexts only guarded
entry to synchronous requests. Cluster clients do not appear in membership,
so topology departure alone could not remove their persisted PID subscriptions.

## Decision

Reuse PR #1487's changes within the existing owners:

- Dispatch subscriber requests on the delivery actor's turn and collect results
  with mailbox reentry. Keep completion state local to each batch.
- Add optional context-aware request and identity-lookup methods without
  changing the existing Context, IdentityLookup or Future interfaces.
  The default request context and distributed-hash lookup honor caller
  cancellation. Future cancellation ends waiting; it does not stop recipients.
- Watch remote client delivery actors and consume registered Stopped or
  AddressTerminated notifications on the topic mailbox. Remove only PID subscriptions at an evidenced
  failed client address. Member departures retain their topology owner.
  Timeouts and virtual identities do not authorize removal.
- Persist cleanup through the existing rollback-aware subscription store path.

## Consequences

Public interfaces remain source compatible. A legacy custom Context or
IdentityLookup cannot be interrupted during its synchronous call; it must
implement the optional method to support in-flight cancellation. Custom
publishers, retry callbacks and stores must return cooperatively.

Overlapping batches retain futures and continuations until acknowledgement or
timeout. This removes acknowledgement head-of-line blocking without adding an
in-flight bound. Applications still need producer admission limits and suitable
subscriber timeouts. Neither cancellation nor a publish acknowledgement implies
exactly-once delivery or subscriber processing.

Endpoint failure is stronger evidence than an acknowledgement timeout, but may
still reflect a temporary disconnect. Applications must maintain subscriptions.
Go retains persisted clients absent from topology rather than copying .NET's
activation-time pruning of all nonmember PIDs.

Raw endpoint EventStream events are not consumed by topics: they can name a
retired connection and must first pass the remote manager's owner validation.
A graceful delivery-actor stop is sufficient watch evidence even before its
connection closes. Failed cleanup saves retain the consumed watch record to
avoid repeatedly rewatching a dead actor; another failure signal can retry
cleanup after storage recovers.

The pinned comparison, guarantees and owner-boundary coverage are recorded in
[the delivery comparison](../compliance/pubsub-delivery-parity.md).
