# Validate remote batch references before decoding

Treat every lookup index in a received message envelope as untrusted. At the
batch decoding boundary, reject nil batches and envelopes, negative or
out-of-range target/type indexes, and invalid or nil referenced senders before
indexing, cloning, decoding or delivering that envelope.

Target and type indexes are zero-based. Sender zero means no sender, even with
an empty sender table; positive sender indexes are one-based. Preserve these
wire semantics and clone a sender PID before applying a per-envelope request ID.
Do not mutate the shared sender lookup entry.

Keep regression coverage at the batch-reader delivery boundary: malformed
references return errors without delivery, and valid messages preserve order,
sender identity, headers and request IDs. Codec tests belong to the serializers.
