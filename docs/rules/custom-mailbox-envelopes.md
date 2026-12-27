# Preserve message semantics through envelopes

Priority queues must inspect the shallow envelope payload for `PriorityMessage`
while enqueueing the original item. Wrapping must preserve priority, clamping,
default priority and FIFO within a priority, together with payload, sender and
headers. `TestPriorityQueueOrdering` checks raw and mixed wrapped messages using
both production queue backends with deterministic enqueue-then-drain ordering.

## Keep nil payloads distinct from empty queues

Default mailbox queues return nil when empty. Normalize raw nil user payloads
to a nonnil internal entry before enqueueing, including recursively expanded
batch elements, and restore nil before invocation and processing callbacks.
Posting and processing observers must see the same original payload. Leave
existing envelopes intact so sender and header metadata survive delivery.
`TestMailboxNilPayloadProgress` protects delivery, draining, later scheduling,
batch expansion and observer semantics across all built-in default mailbox
queue variants with controlled dispatch.

## Normalize envelopes before remote batching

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
