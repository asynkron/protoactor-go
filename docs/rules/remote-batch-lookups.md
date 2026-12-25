# Validate remote batch references before decoding

Treat every lookup index in a received message envelope as untrusted. At the
batch decoding boundary, reject nil batches and envelopes, negative or
out-of-range target/type indexes, and invalid or nil referenced senders before
indexing, cloning, decoding or delivering that envelope.

Target and type indexes are zero-based. Sender zero means no sender, even with
an empty sender table; positive sender indexes are one-based. Preserve these
wire semantics and clone a sender PID before applying a per-envelope request ID.
Do not mutate the shared sender lookup entry.

Proto.Remote .NET may omit a local sender's address. Restore an empty sender
address from the connected server's advertised address, leaving explicit
forwarded addresses intact. This is a batch sender compression rule, not a
general rule that every empty PID address means the local system. Apply the
address and per-envelope request ID without changing the table entry. Cover
these together at the receiving process boundary so correct helper behavior
cannot hide a missing peer-address handoff in the reader.

Keep regression coverage at the batch-reader delivery boundary: malformed
references return errors without delivery, and valid messages preserve order,
sender identity, headers and request IDs. Codec tests belong to the serializers.
