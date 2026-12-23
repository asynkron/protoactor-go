# Normalize envelopes before remote batching

Root sender middleware passes `actor.MessageEnvelope` values to mailboxes.
The endpoint writer mailbox must extract the message before adding it to a
batch: actor contexts unwrap only the top-level envelope, not batch elements.
The inner `remoteDeliver` owns the remote payload, sender, target and headers;
outer middleware metadata must not replace them. Apply the same normalization
to endpoint control messages, preserving batch order and size.

Keep actor-wide envelope unwrapping shallow. Protect this boundary with
`TestEndpointWriterMailboxDeliversWithSenderMiddleware` and
`TestEndpointWriterMailboxHandlesWrappedTermination`, which exercise the real
mailbox and writer with a recording transport and synchronous dispatch.
