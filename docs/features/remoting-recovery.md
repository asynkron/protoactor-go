# Remoting send-failure retirement and replacement delivery

Feature **F7** lets an actor application developer resume later request/reply
delivery after a failed remoting endpoint is retired. A replacement at the same
address remains usable even when late transport events arrive from the old owner.
This is background library and gRPC behavior with no standalone UI or HTTP routes.
The current story is [F7-US1](user-stories/F7-US1.md); see the
[inventory](README.md) for manifests and identity policy.

Reviewed against source on 2026-12-25, including merged change `30e362a5` (#1490).
The [connection lifecycle guide](../remote/connection-lifecycle.md) contains the
broader lifecycle inventory and pinned .NET comparison.

## Delivery and recovery

1. Construct remoting with `NewRemote` and call `Remote.Start` on both actor
   systems. Start registers the address resolver and Remoting gRPC service.
   Ordinary actor requests use that resolver; `Remote.SendMessage` also enters
   the manager's delivery path.
2. If sending a batch fails, the writer publishes termination carrying its
   internal endpoint identity before stopping. Local cleanup cancels the receive
   stream and closes its connection.
3. The manager retires that owner, removes its peer index and conditionally
   deletes that cached instance. Its writer and watcher terminate. A later
   delivery can create an independent lazy endpoint.
4. When a peer and target actor are available at the same address and actor ID,
   a later request can receive a reply through the replacement.
5. Late connection or termination events carrying the old endpoint identity
   cannot evict or alter the replacement. Connected notifications do not create
   a missing cached endpoint. Explicit address-only
   `EndpointTerminatedEvent{Address: address}` retains administrative removal
   semantics, including member-removal callers; later delivery may reconnect.

A failed send is uncertain: it may already have reached the peer. Remoting
does not replay the failed batch or provide per-message delivery acknowledgements.
A request may still receive a reply, or its configured future timeout may finish
with `actor.ErrTimeout`. Neither the send error nor the timeout proves
non-delivery. A fire-and-forget message in that batch has no reliable negative
acknowledgement; the send error is logged. Other messages racing endpoint stop
gain no delivery guarantee.

Applications that retry must define their own idempotency policy. A later send
is a new delivery attempt, not recovery of the original batch. Unsent delivery
rejected before an established stream follows the existing dead-letter path;
the lifecycle guide distinguishes writer and manager rejection behavior.

Registered remote watches receive `actor.Terminated` with
`TerminatedReason_AddressTerminated` when their endpoint terminates. This
reports lost address connectivity, not proven application actor death. A new
connection does not silently reinstall those watches; applications must
explicitly register required watches again.

## Ownership and entry points

The `remoting` slice owns the reviewed ports in the
[backend manifest](backend-entry-points.json). Go ports are `NewRemote`,
`Remote.Start`, `Remote.SendMessage` and `Remote.Shutdown`.
Start registers `endpointReader.Receive` as the bidirectional gRPC
`/remote.Remoting/Receive` stream. Other Remoting RPCs are outside this review.

| Source | Responsibility |
| --- | --- |
| [server.go](../../remote/server.go) | Constructs remoting, registers address resolution and the service, exposes delivery and shutdown. |
| [endpoint_writer.go](../../remote/endpoint_writer.go) | `sendEnvelopes` publishes termination before stopping on send failure; `publishTermination` carries the owner identity. |
| [endpoint_manager.go](../../remote/endpoint_manager.go) | `removeEndpoint` removes only the matching owner and peer index; `ensureConnected` lazily obtains later endpoints. |
| [endpoint_watcher.go](../../remote/endpoint_watcher.go) | Reports lost connectivity to registered watches and stops. |
| [endpoint_reader.go](../../remote/endpoint_reader.go) | Receives negotiated peer streams and dispatches incoming batches. |
| [remote_grpc.pb.go](../../remote/remote_grpc.pb.go) | Declares the Receive stream under `remote.Remoting`. |

Endpoint identity is internal and is not serialized. Use keyed lifecycle-event
literals. This inventory changes no runtime behavior or protobuf protocol.
It introduces no new architecture or prevention policy.

## Reviewed evidence and limits

The exact Go declaration
[`TestEndpointSendFailureRetiresOwnerAndReconnects`](../../remote/endpoint_recovery_test.go)
is direct story evidence. It wraps only the first real client stream, injects a
batch-send failure and holds post-handshake receive until local cancellation.
Handshakes, serialization, gRPC cleanup, endpoint actors and replacement
request/reply delivery remain real.

The test observes connection shutdown, remote-watch AddressTerminated, local
writer/watcher completion, failed-request timeout and old peer-index removal.
It then observes same-address replacement replies, successful requests after
deliberately late old-owner events, and delivery after an explicit address-only
termination. Recorded peer payloads exclude the injected failed batch.
Channels, a request/reply barrier and stream cancellation control ordering;
deadlines bound hangs and the request's configured timeout, not product speed.
This existing coverage is retained without duplicate documentation-shape tests.

The injection prevents that batch from being sent; it cannot establish that a
real network send error always means non-delivery. Arbitrary network-fault
ordering, cross-language interoperability, cluster failover and automatic watch
restoration have no mapped execution evidence here. The last is deliberately
unsupported behavior, not a recovery promise.

The test was inspected as source; no executed result is claimed here.
Native feature validation checks metadata, paths, joins and ownership.
Independent candidate validation and ordinary native quality supply separate
acceptance evidence.
