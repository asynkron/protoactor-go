# Envelope-aware receive-timeout exemption

Feature **F13** lets an actor application developer receive a pending inactivity
notification despite marked traffic, while keeping the message payload, sender
and headers available. This is background Go library behavior with no HTTP
routes or standalone UI. See [current story F13-US1](user-stories/F13-US1.md)
and the [inventory](README.md). Reviewed against source on 2026-12-28,
including merged `77b0cf0d` (#1550) and the request-envelope behavior present
at `3eba3cfa` (#1568).

## Public API and behavior

On an actor turn, call `Context.SetReceiveTimeout(d)`. Durations below 1ms
disable the timer. Implement `NotInfluenceReceiveTimeout()` on payload types
whose arrival should not count as activity. Deliver them with
`RootContext.Send`, raw or inside one `*MessageEnvelope`, or through
`RootContext.RequestFuture`.

- The runtime checks `NotInfluenceReceiveTimeout` on
  `UnwrapEnvelopeMessage(md)` and dispatches the original message or envelope.
  Unwrapping is one pointer-envelope layer, not recursive.
- Marked traffic leaves an armed or already-pending timeout intact. Payload,
  sender and headers remain available to the actor. A future request preserves
  payload and headers while replacing the sender with the future PID, allowing
  a reply to complete the future.
- Ordinary traffic stops and resets an active timeout around message handling.
  `Context.CancelReceiveTimeout()` disables it; a subsequent
  `SetReceiveTimeout` can arm it again. Reset, cancellation and rearming
  invalidate expired callbacks from an old generation.
- The mailbox accepts a current timer tick once, clears the configured duration
  to zero and delivers `ReceiveTimeout`. Replayed or stale ticks are discarded.
  `Context.ReceiveTimeout()` observes the configured duration. Set the timeout
  again on an actor turn when another notification is wanted; this is not a
  periodic-notification guarantee.

The public Context timeout methods and root delivery methods belong to the
existing `actor-runtime` slice in the
[backend manifest](backend-entry-points.json). The private
`actorContext.InvokeUserMessage` receiver owns runtime classification; it is
not registered as an application API port.

## Source and independently reviewed evidence

| Source | Responsibility |
| --- | --- |
| [context.go](../../actor/context.go) | Public Context timeout setting, cancellation and duration observation. |
| [messages.go](../../actor/messages.go) | Marker interface and ReceiveTimeout notification. |
| [actor_context.go](../../actor/actor_context.go) | SetReceiveTimeout, CancelReceiveTimeout, timer generation lifecycle, InvokeUserMessage payload classification and original-message dispatch. |
| [message_envelope.go](../../actor/message_envelope.go) | Single-layer UnwrapEnvelopeMessage and requestEnvelope payload/header preservation. |
| [root_context.go](../../actor/root_context.go) | Public Send and RequestFuture; future sender substitution and delivery. |

The exact framework `go` declaration
`TestReceiveTimeout_ExpiredCallbackOverlapsMessage` in
[receive_timeout_test.go](../../actor/receive_timeout_test.go) is direct story
evidence. It pauses a real timer callback before enqueue, processes actor work,
then releases the callback. FIFO completion barriers observe mailbox outputs:

- `raw`, `envelope` and `future` cases observe the marked payload and expected
  sender/header values, preserve the pending timeout, and reject replay after
  its once-only delivery.
- `reset`, `cancel` and `rearm` cases reject the old expired callback,
  observe the configured duration, and accept a current tick only once.

The test uses channels and barriers; its deadlines bound a stuck harness rather
than assert product speed. Reuse this owning-boundary coverage without duplicate
documentation tests. See the adjacent
[message classification rule](../rules/message-envelope-classification.md).

These are inspected source and test declarations, not execution receipts.
Sub-millisecond disabling is source-reviewed only in this mapping. Nested
envelopes, remote transport, arbitrary middleware mutation and periodic timing
guarantees are not established by this slice. Native manifest validation checks
metadata, paths, joins and ownership; candidate validation and ordinary native
quality provide separate acceptance evidence.

