# Endpoint message handling: Go and .NET

This source comparison for fk303 uses Go
`ed0f909986fb26df7731500f7179b8c6b64a54e3` and .NET
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Relative Go links describe the
delivery commit containing this document; that commit adds codec-error isolation
and boundary tests. No Go/.NET live interoperability run is claimed. Sender PID
translation and reply routing belong to the separate compatibility task.

## Delivery traces

A plain Go send reaches [process.SendUserMessage](../../remote/remote_process.go),
which unwraps the actor envelope into application payload, headers and sender.
[Remote.SendMessage](../../remote/server.go) stores those values in remoteDeliver.
[endpointWriter.sendEnvelopes](../../remote/endpoint_writer.go) performs any
root-only conversion, resolves serializer `-1` to DefaultSerializerID, encodes
the payload and builds lookup tables and per-message wire metadata. gRPC carries
the enclosing RemoteMessage. The [reader](../../remote/endpoint_reader.go)
validates references, decodes using the envelope's serializer ID, performs any
root-only conversion and sends the payload directly when headers/sender are
absent, otherwise restoring an actor.MessageEnvelope.

With sender middleware, the application envelope is still unwrapped at the
remote process. Middleware may also wrap the internal remoteDeliver while it
travels to the writer actor. The [custom mailbox](../../remote/endpoint_writer_mailbox.go)
strips that outer envelope before batching. Application metadata inside
remoteDeliver remains authoritative: outer transport headers must not overwrite
it. The rest of the trace is identical to a plain send.

.NET's [RemoteProcess] forwards to [RemoteEndpointBase.SendMessage], which
unwraps payload/sender/header into RemoteDeliver. Channels feed
[MessageBatchFactory.CreateBatch]; it converts only root messages, serializes
and copies application headers into each wire envelope. [RemoteMessageHandler]
decodes and restores headers before delivery through an undecorated root context.
Its channel-based endpoint has no direct counterpart to Go's custom actor
mailbox and the latter's outer middleware envelope.

## Per-behavior assessment

| Behavior | Go evidence | .NET evidence at the pinned revision | Assessment and outcome |
| --- | --- | --- | --- |
| Plain/middleware payload and headers | process, writer/mailbox and reader above; [TestEndpointWriterMailboxDeliversWithSenderMiddleware](../../remote/endpoint_writer_mailbox_test.go), [TestEndpointReaderDeliversBatchMetadata](../../remote/endpoint_reader_batch_test.go) | [RemoteEndpointBase.SendMessage], [MessageBatchFactory], [RemoteMessageHandler] | Equivalent application metadata contract; preserve the Go-specific outer-envelope stripping already present from the middleware fix. Existing writer test independently decodes protobuf and JSON bytes. |
| Serializer selection | [serializer.go](../../remote/serializer.go), writer; same mailbox test exercises explicit IDs 0/1 and configured default 1 | [Serialization] registers IDs 0/1 and selects outbound serializers by supported type and priority; inbound uses the transmitted ID | Intentional API difference: Go uses registration-order IDs and explicit selection, with default fallback only for -1 in the writer. Preserve IDs and custom serializer registration; no priority abstraction added. |
| Unknown type and malformed payload | [proto_serializer.go](../../remote/proto_serializer.go), [json_serializer.go](../../remote/json_serializer.go), [serializer_test.go](../../remote/serializer_test.go) | [Serialization] delegates to registered codecs and throws on an unavailable serializer; [RemoteMessageHandler] catches decode errors | Preserve Go's unknown-protobuf-type error (the earlier unknown-type fix), JSON unknown-type fallback to JSONMessage, invalid-ID errors and JSON unknown-field behavior. A codec error now rejects one incoming envelope. |
| Root conversion and error isolation | reader and writer; [TestEndpointReaderContinuesAfterCodecFailure](../../remote/endpoint_reader_batch_test.go) covers invalid protobuf/JSON, unknown protobuf type, invalid ID and root conversion failure between valid messages | [MessageBatchFactory] converts outbound roots; [RemoteMessageHandler] converts inbound roots inside its per-envelope catch | Align Go's returned-error handling: log type, serializer ID, target and error; continue without delivering the failed message. Preserve order and later application headers. Exported codec errors remain unchanged. See [ADR 0008](../adrs/0008-remote-envelope-codec-errors.md). |
| Malformed/security-sensitive traffic | reader validation and protected-message branches; existing [batch reference tests](../../remote/endpoint_reader_batch_test.go), [access-control tests](../../remote/access_control_test.go) | [RemoteMessageHandler] dispatches system messages and indexes batch tables | Intentional Go protections remain stricter: do not copy .NET's broader system-message dispatch or relax Go lookup validation. Codec isolation does not bypass handshake, member blocking or envelope-count limits. |
| Configured transport byte limits | [config.go](../../remote/config.go), [config-opts.go](../../remote/config-opts.go), [Remote.Start](../../remote/server.go), writer.initializeInternal; [TestEndpointConfiguredGRPCMessageLimits](../../remote/endpoint_size_test.go) | [RemoteConfig], [ConnectionRunner] passes ChannelOptions to GrpcChannel and CallOptions to Receive; [GrpcNetRemote] sets MaxReceiveMessageSize=null; [HostedGrpcNetRemote] uses the application's host | Preserve Go gRPC defaults and caller-supplied server/dial/call options, including append order and later-option precedence. Do not import .NET's unlimited standalone receive default. Hosted .NET limits belong to application gRPC registration; no direct Go Config equivalent to Kestrel hosting is needed. |

## Encoded byte boundary

Matching serializer IDs do not imply arbitrary JSON interoperability. Go's ID 1
uses protobuf JSON names/encoding for registered protobuf types and preserves
unknown types as JSONMessage. The pinned .NET [JsonSerializer] uses
System.Text.Json and assembly-qualified CLR type names, and throws when its type
cannot be resolved. Its [ProtobufSerializer] also throws for unknown descriptors.
Keep these existing codec models; generic CLR JSON bridging has no direct Go
counterpart and is outside this endpoint change. Application schemas/codecs must
be agreed between peers; this source comparison does not certify their wire
compatibility. The common endpoint behavior established here is preservation of
the selected codec's ID/data and isolation of reported decode failures.

Limits govern an encoded RemoteMessage, not an individual actor payload. Batch
headers, envelopes and lookup tables count toward that size; transport framing
is separate. Handshake messages use the same stream limits. Large batches may
exceed a limit even if each actor payload fits; no automatic split or retry
guarantee is added here. Operators can tune existing gRPC options and batch size.

The new transport test starts the production Remote server on loopback with an
ephemeral port and uses endpointWriter.initializeInternal, including the actual
handshake and configured CallOptions. For server-receive and client-send cases,
the fixture is a one-envelope JSON batch containing a header and lookup tables.
For server-send and client-receive cases it is the real ConnectResponse, with a
controlled member ID. Each limit is one byte above the smaller fixture's
`proto.Size`; adding two ASCII bytes makes the larger fixture one byte over the
same boundary. Assertions check both encoded sizes explicitly, away from
protobuf length-varint transitions.

Below the boundary, batches deliver the expected payload/header, and response
cases establish a connection. Above it, server-receive/client-receive report
ResourceExhausted on receive, client-send on Send, and server-send during the
handshake. Oversized batches deliver nothing. Each direction first installs a
permissive limit and then the tested limit, covering append/override behavior.
The writer's existing receive loop has a passive observer; there is no competing
Recv. Handler completion synchronizes inspection of deliveries. Harness
deadlines only bound hangs; no sleeps or speed assertions are used.

## Verification and scope

The tests above are authored acceptance coverage, not execution results.
Faktorial's ordinary native run-quality owns Windows `.\make.cmd quality`:
shared revive lint and uncached full root-module tests include `remote/...`,
with runner-owned Consul/etcd/ZooKeeper setup when needed. See
[canonical quality](../../internal/quality/README.md). Build ran formatting and
`git diff --check` only; no lint, tests or typechecks ran in the agent session.
The bounded naming scan of actor, remote, cluster and testkit led to no unrelated
renames. New helpers use descriptive Go names and comments on exported methods.
Existing middleware, serializer, malformed-reference and security tests remain
because they independently protect relevant contracts; no tests were deleted.
There are no task-specific source-proof scripts or additional runtime notes.

[RemoteProcess]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/RemoteProcess.cs
[RemoteEndpointBase.SendMessage]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/RemoteEndpointBase.cs
[MessageBatchFactory.CreateBatch]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/MessageBatchFactory.cs
[MessageBatchFactory]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/MessageBatchFactory.cs
[RemoteMessageHandler]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/RemoteMessageHandler.cs
[Serialization]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Serialization/Serialization.cs
[JsonSerializer]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Serialization/JsonSerializer.cs
[ProtobufSerializer]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Serialization/ProtobufSerializer.cs
[RemoteConfig]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/RemoteConfig.cs
[ConnectionRunner]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/Endpoints/Runner/ConnectionRunner.cs
[GrpcNetRemote]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/GrpcNet/GrpcNetRemote.cs
[HostedGrpcNetRemote]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/GrpcNet/HostedGrpcNetRemote.cs
