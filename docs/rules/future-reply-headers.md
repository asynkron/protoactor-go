# Future reply envelopes

`Future.Result()` returns the reply payload and its completion error. Use
`actor.ResultWithEnvelope(pending)` to also read a reply's headers and sender:

```go
pending := system.Root.RequestFuture(target, request, timeout)
reply, err := actor.ResultWithEnvelope(pending)
if err != nil {
    return err
}
payload := reply.Message
correlationID := reply.GetHeader("correlation-id")
```

The actor must reply with a `MessageEnvelope` carrying those headers. A plain
reply is returned in a new envelope with nil headers and sender. An envelope
without headers retains a nil header map; an explicitly empty map stays empty.
`GetHeader` returns an empty string for an absent key. A nil payload can still
be a successful reply, represented by a non-nil envelope.

For futures created by this package, completion snapshots the winning envelope
and copies its header map. Every `ResultWithEnvelope` call returns an independent
envelope and header map. Callers may change these without affecting the sender,
the future, or other readers. The payload and sender PID retain their original
references; they are not deep copied. The sender must not mutate the envelope
or headers while delivery is in progress.

Timeouts and dead letters return the same error as `Result()` and a nil envelope.
Headers from an enveloped dead letter are discarded. Duplicate and late replies
cannot replace a completed payload or its metadata. All result readers and
`Wait()` observe completion only after the future PID has been removed.

`PipeTo` and `ReenterAfter` continue to receive the payload or completion error.
The `Future` interface is unchanged, so existing implementations remain valid.
For a custom `Future`, `ResultWithEnvelope` wraps its `Result()` value and copies
any envelope and headers it returns. Metadata previously discarded by a custom
implementation cannot be recovered.

Outgoing request header propagation is independent of this API. This API
retrieves headers supplied by the reply; it does not add headers to requests.
