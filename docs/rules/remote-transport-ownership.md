# Keep remote transport ownership explicit

Connection establishment owns its gRPC connection and streams until the complete
handshake succeeds. Close every failed attempt before returning or retrying;
only an established connection transfers to actor stop/restart cleanup and its
disconnect metric. End the receive loop after publishing a disconnect event.

A failed send must retire its own cached endpoint before local cleanup cancels
the receive loop. Do not rely on that loop to report local cancellation. Bind
transport lifecycle events to the endpoint instance and conditionally remove
that instance, so concurrent or late failures cannot retire a replacement at
the same address. Address-only administrative termination remains explicit.
Never replay a batch whose failed send has an unknown delivery outcome.

Unregister incoming streams on every exit. A reader must not close a shutdown
channel whose producer may already hold a reference. Use a reader-owned
completion signal to release its notifier independently of manager shutdown.

Select the serializer separately for each delivery, resolving the remoting
`-1` sentinel to `DefaultSerializerID` before encoding. Put that same resolved
ID on the envelope. Preserve ordering, headers and PID request IDs when invalid
messages are skipped.

On receipt, isolate returned codec and root-conversion errors to the affected
envelope. Log the error, type, serializer ID and target, then continue with later
deliveries. Keep malformed-reference errors, envelope-count limits, handshake
requirements and protected-message restrictions at their existing rejection
boundaries. Never turn untrusted indexes into recoverable codec failures.

Protect these contracts at the transport/mailbox boundary with deterministic
failure injection, actual gRPC completion and independent wire decoding.
Deadlines may stop a hung harness; sleeps, global goroutine counts and arbitrary
speed thresholds do not prove ownership or delivery. Codec-only round trips do
not establish that remoting honors the requested codec.
