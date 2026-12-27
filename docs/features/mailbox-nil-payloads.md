# Default mailbox nil user-payload preservation

Feature **F10** lets an actor application developer post valid nil user work
without losing it or preventing pending and later work from draining. This is
background Go library behavior with no HTTP routes or standalone UI. The current
story is [F10-US1](user-stories/F10-US1.md); see the [inventory](README.md).

Reviewed against source on 2026-12-27, including merged change `5d532026` (#1534).

## Selection and observable behavior

Before spawning, select a producer through `actor.WithMailbox`, for example
`actor.WithMailbox(actor.Unbounded())`. The supported default mailbox producers
are `Unbounded`, `UnboundedLockfree`, `Bounded`, `BoundedDropping`,
`UnboundedPriority` and `UnboundedPriorityMpsc`. A direct mailbox caller must
register its invoker and dispatcher before posting.

- `Mailbox.PostUserMessage(nil)` accepts a bare nil user payload. Legacy
  `MessagePosted` and queue-aware `MessagePostedToMailbox` callbacks see the
  original nil before enqueueing; the queue-aware event identifies user work.
- The mailbox substitutes a private nonnil queue item for bare nil, so queue
  emptiness and a nil payload are distinct. It restores nil before
  `InvokeUserMessage`, `MessageReceived` and `MessageProcessed`; the private
  representation does not escape through those callbacks.
- A raw `MessageBatch` or a `*MessageEnvelope` carrying a batch recursively posts
  its children before posting the original batch or batch envelope. Expansion
  stops at depth 32. Children are posted as their own values; they do not inherit
  envelope metadata. Priority ordering can still affect subsequent delivery.
- A nonnil `*MessageEnvelope` whose `Message` is nil remains the original
  envelope. Its sender and headers are retained, as are those of a batch envelope.
- Processing continues after nil work. Once pending user work drains,
  `UserMessageCount()` reaches zero, and a later post schedules processing again.

## Ownership and limits

The existing `actor-runtime` slice owns the public Go entry points in the
[backend manifest](backend-entry-points.json). Existing priority-producer and
`WithMailbox` identities are reused.

| Source | Responsibility |
| --- | --- |
| [mailbox.go](../../actor/mailbox.go) | `Mailbox.PostUserMessage` contract; default mailbox posting, batch expansion, nil encoding/decoding, callbacks and scheduling. |
| [unbounded.go](../../actor/unbounded.go) | `Unbounded` producer. |
| [unbounded_lock_free.go](../../actor/unbounded_lock_free.go) | `UnboundedLockfree` producer. |
| [bounded.go](../../actor/bounded.go) | `Bounded` and `BoundedDropping` producers and capacity policies. |
| [unbounded_priority.go](../../actor/unbounded_priority.go) | `UnboundedPriority` and `UnboundedPriorityMpsc` producers. |
| [props_opts.go](../../actor/props_opts.go) | `WithMailbox` selects the producer on Props. |

This contract concerns user messages in these default mailboxes. Custom mailbox
implementations and nil system messages are outside its scope. Bounded capacity,
dropping, suspension and priority policies still apply; nil preservation adds no
global FIFO, retry or replay guarantee. An invoker panic follows existing
escalation and does not produce a processed event. Choose a supported producer
before spawning; no nil-specific retry or restart is needed for later work.

## Reviewed evidence

Go declaration [`TestMailboxNilPayloadProgress`](../../actor/mailbox_nil_test.go)
is direct story evidence at the mailbox/invoker boundary. It constructs all six
production producers, with capacity 32 for bounded cases, and uses the controlled
`parityDispatcher` from
[supervision_lifecycle_test.go](../../actor/supervision_lifecycle_test.go).
It posts bare nil, ordinary work, raw and enveloped batches and a nil-payload
envelope. Literal expected sequences check invoker delivery and legacy and
queue-aware observer values. Identity and header assertions check original
envelopes; queue counts reach zero after both the initial drain and a later post.

The test uses explicit dispatch with no sleeps or elapsed-speed assertions. Keep
this existing deterministic coverage; no duplicate behavior test is needed.
This is inspected test source, not an execution receipt. It does not establish
end-to-end actor delivery, concurrency, remote transport, full-capacity dropping
or nil system-message handling. Native structural validation checks metadata,
paths, joins and ownership. Independent candidate validation and ordinary native
quality remain separate acceptance checks.
