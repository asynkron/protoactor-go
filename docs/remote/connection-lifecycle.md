# Remoting connection lifecycle

This inventory compares Go base `ed0f909986fb26df7731500f7179b8c6b64a54e3`
with .NET `6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Relative Go links
describe the delivered repair in the same commit as this document; the
[pinned Go writer][go-writer] and [manager][go-manager] preserve the comparison
baseline. This is a source comparison and a description of committed behavioral
coverage, not a claim that Go/.NET interoperability or the .NET tests were run.
Membership, placement and cluster failover are outside this work.

## Inventory and decisions

| Behavior | Go evidence | Pinned .NET evidence | Assessment and delivered outcome |
| --- | --- | --- | --- |
| Initial attempts | [Writer initialize and initializeInternal][go-writer], [Config](../../remote/config.go) | [ConnectionRunner.RunAsync, ShouldStop][net-runner], [EndpointWriterOptions][net-options] | Go makes `max(1, MaxRetryCount)` total handshake attempts (default five). .NET allows an initial attempt plus `MaxRetries` retries (default three), resetting failure statistics after negotiation. These settings are deliberately not normalized: they have different existing meanings. |
| Delay and cancellation | [Writer initialize][go-writer], [manager stop][go-manager]; `TestRemoteShutdownCancelsPendingConnection` in [recovery coverage](../../remote/endpoint_recovery_test.go) | [ConnectionRunner.RunAsync][net-runner], [ServerConnector.Stop][net-connector] | Go waits two seconds between unsuccessful attempts, selecting manager cancellation; blocklist rejection is terminal. .NET computes `FailureCount * RetryBackOff + Random.Next(500)` milliseconds. Despite the options comment describing exponential delay, this runner implements linear delay plus jitter, and its `Task.Delay` has no stop token. Retain Go's established cancellable policy; no new backoff abstraction or .NET timing parity is needed. |
| Failed negotiation and transport ownership | `TestEndpointWriterConnectionOwnership` in [writer tests](../../remote/endpoint_writer_test.go), `TestEndpointWriterHandshakeTimeout` and `TestEndpointWriter_HonorsBlockedResponseWithoutRetrying` in [access-control tests](../../remote/access_control_test.go) | [ConnectionRunner.NegotiateAsync][net-runner], [ServerConnector][net-connector] | Go owns each connection and cancellation function until a valid unblocked response; every failed attempt closes its connection. Its handshake timeout does not become a healthy stream deadline. Both implementations terminate blocked negotiation. The repaired blocklist test counts real protocol attempts instead of asserting machine speed. |
| Send/receive failure and endpoint removal | [Writer](../../remote/endpoint_writer.go), [manager removeEndpoint](../../remote/endpoint_manager.go), `TestEndpointSendFailureRetiresOwnerAndReconnects` | [ConnectionRunner][net-runner], [EndpointManager.OnEndpointTerminated][net-manager] | Previously a failed Go send stopped the writer, whose local cancellation suppressed receive-side termination; the manager could retain a stopped writer. A failed send now publishes owner-bound termination before stopping. Removal clears the peer index, conditionally deletes that cached instance and terminates writer/watcher. Late or concurrent events from it cannot delete a successor. .NET removes and temporarily blocks the address during asynchronous disposal, unblocking in `finally`; Go instead permits an independent lazy replacement immediately after removal. |
| Failed-batch retry and caller errors | [Writer sendEnvelopes](../../remote/endpoint_writer.go), [manager remoteDeliver](../../remote/endpoint_manager.go), [Future](../../actor/future.go); recovery test above | [RemoteStreamProcessor.WriteBatchAsync and RunWriterAsync][net-stream], [RemoteEndpointBase.RejectRemoteDeliver and TerminateEndpoint][net-endpoint] | .NET stashes a failed batch and consumes the stash on a later runner attempt; endpoint disposal rejects remaining messages. Go intentionally does not adopt replay of an uncertain send. The old stash immediately before stopping had no useful retry owner and is removed. A failed request can time out; an unsent delivery rejected before an established stream uses the existing dead-letter path. Detailed limits are below. |
| Remote watches and identity | [endpointWatcher](../../remote/endpoint_watcher.go), [manager peer indexes](../../remote/endpoint_manager.go); recovery test above | [RemoteEndpointBase.ClearWatchers][net-endpoint] | Both report `AddressTerminated` for watches when an endpoint is disposed. Go keeps peer member ID distinct from an address reused after restart. The regression observes remote-watch termination, local writer/watcher termination and removal of the old peer index, then confirms the new peer index survives stale events. No identity failover protocol is added. |
| Same-address restart | `TestRemoteReconnectAfterServerRestart` in [reconnect tests](../../remote/reconnect_test.go), recovery test above | [EndpointManager.GetOrAddServerEndpoint][net-manager], [ConnectionRunner.RunAsync][net-runner], [ConnectionFailTests][net-failure-tests] | Go now has request/reply scenarios for graceful shutdown, abrupt transport shutdown and deterministic send-before-receive-cancellation followed by restart at the same address. .NET source supports reconnection within its runner and lazy endpoint recreation after removal/unblock. The inspected .NET ConnectionFailTests file is entirely commented out; it supplies no active direct counterpart or passing evidence. |
| Controlled shutdown | [Remote.Shutdown](../../remote/server.go), [manager stop](../../remote/endpoint_manager.go), writer ownership tests, `TestEndpointReaderConnectionCleanup` in [reader tests](../../remote/endpoint_reader_test.go), pending-connection test above | [ServerRemoteEndpoint.DisposeAsync][net-server], [ServerConnector.Stop][net-connector], [EndpointManager.StopAsync][net-manager] | Go cancels manager-owned attempts before joining the actor supervisor, closes established writer streams/connections and notifies/unregisters incoming readers. .NET awaits endpoint disposal and connector runner completion. Retain these platform-specific owners. Go's graceful gRPC stop retains its existing ten-second fallback to forced stop. |

## Delivery and failure contract

Remoting has no per-message delivery acknowledgement or automatic safe replay of
an uncertain batch. A gRPC send error does not prove that the peer failed to
apply a message. The endpoint is retired and later sends create a new lazy
endpoint; they do not replay the failed batch. Applications needing retries
must decide how to make their own operations idempotent.

An ordinary request may still receive a reply if it reached the peer; otherwise
its configured future timeout completes with `actor.ErrTimeout`. Do not infer
non-delivery from that timeout. When the writer has no established stream it
sends `actor.DeadLetterResponse` to a sender, or publishes `actor.DeadLetterEvent`
for fire-and-forget delivery. A manager unable to obtain an endpoint publishes
the existing dead-letter event (and handles Watch as address termination).
A fire-and-forget message in an ambiguous failed batch has no reliable negative
acknowledgement; the send error is logged. This change does not invent a
dead-letter or retry guarantee for it or for other queued messages racing stop.

Registered remote watches receive `actor.Terminated` with
`TerminatedReason_AddressTerminated` when their endpoint terminates. This says
the watched address connection was lost, not that an application actor was
proven stopped. A later connection does not silently reinstall those watches.

Transport-generated lifecycle events carry an internal endpoint identity.
Explicit address-only `EndpointTerminatedEvent{Address: address}` publication
retains its administrative meaning, including existing member-removal callers.
Use keyed event literals; the identity field is internal and is not serialized.
The protobuf protocol is unchanged. Connected notifications cannot create a
missing cached endpoint or act on a different owner.

## Verification ownership

The new failure test wraps only the first real gRPC client stream: it injects a
batch send failure and holds the post-handshake receive until local cancellation.
It then checks actual gRPC connection shutdown, watch and actor completion,
timeout behavior, peer-index cleanup, same-address replacement replies and
survival of deliberately late events. The pending-connection scenario waits for
the dialer to start and observes shutdown completion and dial cancellation.
Harness deadlines bound hangs; they are not latency assertions. Existing reader
and failed-handshake coverage remains the owner of those cleanup cases.

No lint, tests, builds or typechecks were executed from the Build agent session.
After commit, ordinary Faktorial `run-quality` targeting review owns acceptance.
The repository Windows entry point is `make.cmd quality`; it runs the shared
`make lint`/`make.cmd lint` implementation and uncached root `go test ./...`,
including `remote/...`, with service readiness/Consul handled by its native
runner. This preserves the issue's remote-suite and full-suite-with-Consul
requirements without a separate focused gate. Passing, failing, skipped or
blocked execution must be reported from the retained native run, not inferred
from this source inventory.

[go-writer]: https://github.com/asynkron/protoactor-go/blob/ed0f909986fb26df7731500f7179b8c6b64a54e3/remote/endpoint_writer.go
[go-manager]: https://github.com/asynkron/protoactor-go/blob/ed0f909986fb26df7731500f7179b8c6b64a54e3/remote/endpoint_manager.go
[net-runner]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/Runner/ConnectionRunner.cs
[net-options]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/EndpointWriterOptions.cs
[net-connector]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/ServerConnector.cs
[net-manager]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/EndpointManager.cs
[net-stream]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/Runner/RemoteStreamProcessor.cs
[net-endpoint]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/RemoteEndpointBase.cs
[net-failure-tests]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.Remote.Tests/ConnectionFailTests.cs
[net-server]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/ServerRemoteEndpoint.cs
