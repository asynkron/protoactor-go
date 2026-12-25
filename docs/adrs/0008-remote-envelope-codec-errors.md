# 0008: Isolate remote envelope codec errors

Status: accepted

## Context

Go at `ed0f909986fb26df7731500f7179b8c6b64a54e3` returns a deserialization or
root-conversion error from the batch reader, which terminates the stream and
discards later unrelated envelopes. Proto.Actor .NET at
`6a5706283022e865f0e490e85ec7a7c5f4f891e0` catches these failures per envelope.
The Go writer already skips individual messages that cannot be encoded.

## Decision

Log returned codec and root-conversion errors with message type, serializer ID
and target, skip that envelope, and continue the batch in order. Preserve stream
rejection for malformed references and existing handshake, batch-count and
protected-message checks. Do not recover arbitrary serializer panics or change
the exported Serialize/Deserialize error contract.

Keep Go's serializer IDs, default-selection sentinel and gRPC option model.
Do not adopt .NET's unlimited standalone receive-size default. See the
[endpoint comparison](../remote/endpoint-message-handling.md) for sources,
intentional differences and transport-boundary coverage.

## Consequences

One unsupported or corrupt actor payload no longer disconnects a healthy peer
or discards valid subsequent deliveries. The rejected message is diagnosed but
not retried or acknowledged to its sender; remoting does not gain a reliable
delivery protocol. Invalid wire references still fail the batch/stream, even
when they follow a skipped codec error. Logs omit payload and header contents.

`TestEndpointReaderContinuesAfterCodecFailure` protects continuation and order
at the receiving process boundary. Existing malformed-reference and remote
security tests retain the rejection contract. Native quality owns execution.
