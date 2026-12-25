# F7-US1: Resume requests after a remoting batch-send failure

Feature: [F7 — remoting send-failure retirement and replacement delivery](../remoting-recovery.md).
Status: **current**. Role: actor application developer.

As an actor application developer, I want later requests to reach an available
replacement after a failed endpoint is retired, so late events from the old
transport do not break recovered request/reply delivery.

## Preconditions and flow

1. Start remoting on both actor systems with a serializable request target.
   A same-address replacement must expose the same target actor ID.
2. Send requests through the registered address resolver or `Remote.SendMessage`.
   A failed batch send publishes owner-bound termination before local cleanup
   cancels its receive stream.
3. The manager removes that cached owner and its peer index; writer and watcher
   terminate and registered remote watches receive AddressTerminated.
4. Send a later request when the peer is available. A lazy endpoint connects to
   the replacement and the request can receive a reply.
5. Continue requesting after late old-owner connection and termination events.
   They cannot evict the replacement. Explicit address-only termination still
   removes the current endpoint administratively; later requests may reconnect.

Expected outcome: later requests receive replies from the replacement and keep
working after stale transport events, without replaying the uncertain batch.

## Failure and recovery boundaries

A send error does not prove that the peer failed to apply a message. The failed
request may still receive a reply or finish with `actor.ErrTimeout`; timeout
also does not prove non-delivery. There is no per-message acknowledgement,
automatic safe replay or reliable negative acknowledgement for an uncertain
fire-and-forget send. Messages racing stop gain no added guarantee.
Applications must decide how to make retries idempotent.

AddressTerminated reports lost connectivity, not proven actor death.
Replacement connections do not silently restore remote watches. Explicitly
re-register required watches after recovery. See the
[connection lifecycle guide](../../remote/connection-lifecycle.md) for existing
dead-letter handling before an established stream and the broader lifecycle.

## Evidence

The [feature page](../remoting-recovery.md) maps owning source and registered
Go/gRPC ports. The [story manifest](features.json) records framework `go`,
path `remote/endpoint_recovery_test.go`, exact declaration
`TestEndpointSendFailureRetiresOwnerAndReconnects`, evidence type `direct`.

That test controls send failure before receive cancellation while observing real
transport shutdown, watch and actor completion, failed-request timeout,
peer-index cleanup, same-address replacement replies, stale-event survival,
administrative termination followed by delivery, and no replay of the injected
failed batch. The injected batch never reaches the network; real send failures
remain ambiguous. Channels and request/reply barriers establish ordering;
deadlines bound hangs and the configured request timeout.

This is inspected test source, not an execution receipt. Arbitrary network-fault
ordering, cross-language interoperability and cluster failover remain outside
mapped coverage. Candidate manifest validation and ordinary native quality are
separate acceptance checks.
