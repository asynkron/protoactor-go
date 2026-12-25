# Go / .NET remoting compatibility

## Compared revisions and scope

Go baseline: `ed0f909986fb26df7731500f7179b8c6b64a54e3`.
Proto.Actor .NET: `6a5706283022e865f0e490e85ec7a7c5f4f891e0`.
The Go delivery adds assessment and transport acceptance to that baseline;
the native verification record identifies the delivered Go commit and results.

This assessment covers server-to-server Remoting PID interpretation and reply
routing. Cluster activation, identity placement and failover remain separate.
The baseline already includes the compressed-sender fix from Go commit
`46943dac` (PR #1412); no additional routing deviation was confirmed in this
comparison. Wire field numbers and routing behavior are retained.

Go links below refer to this document's checkout. The .NET links are immutable
source references at the assessed revision:

- [Remote protocol](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Protos.proto)
- [Actor protocol](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Protos.proto)
- [MessageBatchFactory.CreateBatch](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/MessageBatchFactory.cs)
- [RemoteMessageHandler.HandleRemoteMessage](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/RemoteMessageHandler.cs)
- [RemoteProcess](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/RemoteProcess.cs)
- [PidExtensions](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/PidExtensions.cs)
- [ActorSystem](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/ActorSystem.cs)
- [RootContext](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Context/RootContext.cs)
- [ActorContext.Respond](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Context/ActorContext.cs)

## Behavior matrix

| Behavior | Go owner / coverage | .NET owner | Assessment and delivered outcome |
| --- | --- | --- | --- |
| PID fields | [actor.proto](../actor/actor.proto), `PID` | Actor protocol, `PID` | Equivalent: address string 1, ID string 2, request ID uint32 3. No field changes. |
| Batch fields and references | [remote.proto](../remote/remote.proto), [TestEndpointReaderDeliversBatchMetadata](../remote/endpoint_reader_batch_test.go) | Remote protocol; MessageBatchFactory and RemoteMessageHandler | Equivalent: type names 1, target IDs 2, envelopes 3, senders 4. Type/target indexes start at zero; sender indexes start at one. Envelope fields 1–8 match, including target request ID 7 and sender request ID 8. |
| Current address and local PID | [NewPID](../actor/pid.go), [NewLocalPID / Address](../actor/actor_system.go), [ProcessRegistryValue.Get](../actor/process_registry.go) | ActorSystem.Address / SetAddress, RootContext.SpawnNamed | Both start at `nonhost`; Remoting installs an advertised host:port. Local creation uses the current address. `nonhost` is a local registry sentinel, not a routable peer address. An empty address is not a general local-PID alias in Go. No global PID rewriting is added. |
| Target reconstruction | [deserializeTarget](../remote/endpoint_reader.go) | RemoteMessageHandler, target construction and WithRequestId | Equivalent for server PIDs: batches carry the target ID, not its address. Receiving systems construct a target at their own current address and apply the envelope's target request ID. |
| Local sender address compression | [sendEnvelopes / addToSenderLookup](../remote/endpoint_writer.go), [TestEndpointReaderRestoresDotNetSenderAddress](../remote/endpoint_reader_batch_test.go) | MessageBatchFactory, local-address omission; RemoteMessageHandler, remoteAddress restoration | Intentional encoding difference: Go sends explicit sender addresses; .NET omits the connected peer's local sender address. Both decode explicit addresses; Go restores omitted addresses from the server handshake. Existing fix retained; regression now observes actual reader deliveries. |
| Shared sender table and forwarded PIDs | [deserializeSender](../remote/endpoint_reader.go), reader regression above | MessageBatchFactory, address/ID lookup; RemoteMessageHandler, per-envelope sender request ID | Equivalent destinations: explicit third-party addresses survive forwarding. Go preserves the shared table while applying address/request overrides. A later zero request ID cannot inherit a previous envelope's override. No compression optimization is needed. |
| No sender | [remote_process.go](../remote/remote_process.go), writer/reader above; [TestEndpointReaderDeliversBatchMetadata](../remote/endpoint_reader_batch_test.go) | MessageBatchFactory, null sender; RemoteMessageHandler, sender zero | Equivalent: nil/null sender encodes as index zero; it requires no sender-table entry. Even a nonzero sender request ID cannot create a sender. Headers do not change this rule. Both reader paths, with and without headers, remain covered. |
| Request/reply correlation | [RootContext.RequestFuture / RequestWithCustomSender](../actor/root_context.go), [future.go](../actor/future.go), [TestDotNetRemoting](../remote/dotnet_test.go) | RootContext.RequestAsync, ActorContext.Respond; batch factory/handler request fields | Wire contract equivalent. A request carries its reply PID as sender, and Respond sends to that PID. The reply's target request ID is the original sender request ID. Go's ordinary future uses a distinct process ID; its request ID is normally zero. Live acceptance additionally sends 23, 0 and 42 through one Go reply process and checks both destination and payload IDs. Concurrent .NET futures check independent reply completion. |
| Go-to-Go transport | [TestRemoteWatchAddressAlias](../remote/access_control_test.go), `alias_with_advertised_connection`; [TestEndpointWriterMailboxDeliversWithSenderMiddleware](../remote/endpoint_writer_mailbox_test.go) | No .NET execution involved | Existing real Go request/reply and writer metadata coverage retained. These cases are in full root-module quality. They do not prove live .NET interoperability. |
| Client / proxy conventions | [onConnectRequest](../remote/endpoint_reader.go), [remote_process.go](../remote/remote_process.go) | PidExtensions.TryTranslateToLocalClientPID / TryTranslateToProxyPID / TryGetSystemId; RemoteProcess client endpoint selection | No direct Go client-mode equivalent: .NET uses `$client/<system-id>` addresses and proxy IDs; Go currently requires ServerConnection handshakes and does not translate these IDs. Schema presence of ClientConnection does not imply support. Interop here uses two server endpoints. Client/proxy support would need a separate explicit connection contract, not a string-parsing patch. |

## Request and reply walkthrough

For Go → .NET, Go constructs a remote target using the .NET advertised address
and actor ID. `process.SendUserMessage` unwraps the envelope without changing
its sender. The writer emits the target ID, sender PID, and the sender's
request ID separately. .NET reconstructs the target locally and preserves the
explicit Go sender address. `Respond` addresses its reply to that sender.
The .NET batch places the original Go sender request ID in target field 7.
Go reconstructs the local reply target, including that ID, and delivers to
the registered requesting process.

For .NET → Go, RequestAsync supplies a future PID as sender. The .NET batch
omits that sender's local address. Go's reader uses the peer address from
ServerConnection to restore it and applies sender request field 8 without
changing the shared PID. The Go actor responds to the restored PID. Go sends
the original sender request ID as the reply target request ID; .NET restores
the local target and completes the corresponding future. A forwarded sender
already has its own address and must not be changed to the connected peer.

Both directions use protobuf serializer ID 0 and the shared `actor.PID`
message in the direct fixture. The existing writer test also covers JSON
serializer ID 1. This is not a claim that arbitrary application message
registries, custom serializers or every cluster feature interoperate.

## Native acceptance and prerequisites

`make quality` / `.\make.cmd quality` now owns direct live interoperability.
[internal/quality/dotnet_remoting.go](../internal/quality/dotnet_remoting.go) fetches the exact
.NET commit above into an owned temporary checkout, copies the existing
[gossip-dotnet fixture](../cluster/testdata/gossip-dotnet/README.md) source into
that temporary area, and builds its .NET 8 target. It selects only
the Proto.Remote dependency with `RemotingOnly=true`, avoiding compilation of
the unused cluster fixture path. It executes
`TestDotNetRemoting` under the `dotnet` tag in `./remote`. The fixture's new
`remoting` mode starts no cluster. Required prerequisites are Git, a .NET SDK
able to build net8.0, the .NET 8/ASP.NET Core runtime, and network access to
GitHub and the pinned projects' NuGet dependencies. Missing prerequisites,
build failure, test failure, missing/duplicate/skipped test evidence or cleanup
failure fail quality. There is no silent Go-only fallback.

The test waits for READY, verifies three Go request IDs, sends two senderless
messages, then lets .NET issue concurrent reverse requests and senderless
messages. Explicit process output, actor deliveries and task completion provide
readiness/completion. Deadlines only bound a hung harness; there are no sleeps
or throughput assertions. The Go-only compressed-address test uses fixed wire
inputs at the receiving process boundary. It replaces the weaker direct-helper
test, retaining its forwarding, absent-sender and table-isolation assertions.

Ordinary quality retains the repository's shared revive lint implementation,
Consul dev-agent prerequisite and uncached full `./...` tests, which include
`./remote/...`. No separate remote-only run is claimed. Native records must
report lint, full-suite, remote-package and live interop outcomes independently
when diagnosing a failure. The implementation session ran no tests, lint,
typechecks or builds; runtime interoperability remains unproven until the
native verifier records this candidate's result. The SDK inventory observed
on the build host is not evidence that the fixture builds or executes.

Reassess the matrix and update the pin together when changing the .NET revision,
wire contract, advertised-address behavior or client-mode support. No new
architecture or protocol mechanism is introduced by this delivery.
