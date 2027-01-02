# Inbound remoting codec-error isolation

Feature **F23** lets an actor application developer retain valid later message
delivery when an unrelated inbound payload cannot be decoded or converted from
its root wire representation. This is background gRPC behavior with no
standalone UI or HTTP routes. The current story is
[F23-US1](user-stories/F23-US1.md); see the [inventory](README.md).

Reviewed against source on 2027-01-02, including merged change `043b607b`
(#1489). [ADR 0008](../adrs/0008-remote-envelope-codec-errors.md) records the
existing decision; the [endpoint handling guide](../remote/endpoint-message-handling.md)
provides the broader source comparison. This inventory adds no runtime behavior
or architecture decision.

## Delivery and failure boundary

1. Start remoting and establish an admitted Receive stream with a completed
   peer handshake.
2. Receive a batch containing valid envelopes around one whose decoder or
   root conversion returns an error. The reader validates each envelope's
   target, type and sender references before decoding it.
3. On a returned decode or root-conversion error, log the type, serializer ID,
   target and error, skip that envelope and continue the batch.
4. Deliver valid earlier and later messages in batch order. Later application
   headers and sender metadata follow the ordinary envelope restoration path.

The failed envelope is not delivered, retried or acknowledged to its sender.
Applications own any retry and idempotency policy. There is no reliable-delivery
guarantee or arbitrary serializer-panic recovery. Serializer IDs and exported
codec errors are unchanged; in particular, an unknown protobuf type returns an
error, while an unknown JSON type can use the existing JSONMessage fallback.

Malformed references still return an error, including when encountered after
a skipped codec error; Receive returns that error and terminates the stream.
Earlier deliveries are not rolled back. Authentication, handshake, member
blocking, batch-count limits and protected-message checks remain enforced.
Isolation is not permission to dispatch restricted system messages.

## Ownership and entry point

Reuse the existing `remoting` slice and
`remoting:grpc:Receive:/remote.Remoting/Receive` in the
[backend manifest](backend-entry-points.json), shared with F7 and F22.
There is no new endpoint or HTTP route.

| Source | Responsibility |
| --- | --- |
| [endpoint_reader.go](../../remote/endpoint_reader.go) | `Receive` owns stream admission, handshake and batch-error termination; `handleMessageBatch` validates references, isolates returned errors and dispatches valid messages. |
| [server.go](../../remote/server.go) | `Remote.Start` registers the reader with `RegisterRemotingServer`. |
| [remote_grpc.pb.go](../../remote/remote_grpc.pb.go) | Declares the bidirectional Receive stream under `remote.Remoting`. |
| [serializer.go](../../remote/serializer.go) | Dispatches inbound decoding by transmitted ID and rejects invalid serializer IDs. |
| [proto_serializer.go](../../remote/proto_serializer.go) | Returns errors for malformed protobuf and unknown protobuf types. |
| [json_serializer.go](../../remote/json_serializer.go) | Decodes registered protobuf JSON and retains unknown-type JSONMessage fallback. |

## Reviewed evidence and limits

The exact Go declaration
[`TestEndpointReaderContinuesAfterCodecFailure`](../../remote/endpoint_reader_batch_test.go)
is direct evidence. It feeds valid-before, invalid and valid-after envelopes to
the production reader, recording receiving-process deliveries without a network
or actor mailbox. Five cases cover invalid protobuf, unknown protobuf type,
invalid JSON, invalid serializer ID and returned root-conversion failure.
Each observes exactly two valid deliveries in order and the later trace header.
The custom root fixture supplies a conversion error; production code performs
the skip and continuation. No sleep or speed assertion is needed.

[`TestEndpointReaderRejectsInvalidBatchReferences`](../../remote/endpoint_reader_batch_test.go)
is technical evidence for strict rejection of nil batches/envelopes and invalid
target, type and sender references, with no receiving-process delivery.
It does not exercise a codec failure followed by an invalid reference.
These independent existing tests are retained; no duplicate test is added.

The inspected test source is not an execution receipt. Network stream
continuation and termination, arbitrary serializer panics, live peers and
cross-language interoperability have no mapped execution evidence here.
The later header is asserted directly; this test does not assert sender metadata.
Native manifest validation checks structure, paths, joins and ownership.
Independent candidate validation and ordinary native quality provide separate
acceptance evidence.
