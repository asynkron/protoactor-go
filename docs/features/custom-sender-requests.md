# Request envelope preservation

Feature **F6** lets an actor application developer request as the sending actor
or on behalf of a chosen sender while retaining a caller-supplied payload and
headers. Sender middleware can edit the request headers without changing the
caller's envelope.
This is background Go library behavior with no HTTP routes or standalone UI.
The current story is [F6-US1](user-stories/F6-US1.md); see the
[inventory](README.md) for manifests and identity policy.

Reviewed against source on 2026-12-28, including merged changes `31adce4b`
and `3eba3cfa` (#1568).

## Request and reply behavior

Call `RootContext.RequestWithCustomSender(target, message, sender)` from a root,
or `Context.RequestWithCustomSender(target, message, sender)` during an actor
turn. For an ordinary actor request, call `Context.Request(target, message)`
during an actor turn. All three create a request envelope before sender
middleware and dispatch:

1. A raw message becomes the request payload with no initial headers.
2. For a nonnil `*MessageEnvelope`, retain its immediate `Message` and copy its
   header map into a new request envelope. Payload objects are shared, not cloned.
3. For custom-sender requests, assign the explicit `sender`, replacing the
   original envelope sender even when the explicit sender is nil. For ordinary
   actor `Context.Request`, replace it with the requesting actor's `Self()`.
4. Run configured sender middleware on the request envelope, then deliver it.
   Header edits affect the request seen by the receiver but leave the caller's
   original headers unchanged.
5. The receiver reads `Message()`, `Sender()` and `MessageHeader()`. With a
   nonnil sender, `Respond` routes a reply to that chosen PID.

For example, a pointer envelope containing payload `P`, sender `A` and header
`request-id=42`, sent with explicit sender `B`, delivers `P` with sender `B`.
If middleware changes the request header to `request-id=middleware`, the receiver
sees that value while the caller still owns `P`, sender `A` and `request-id=42`.
Supplying nil instead of `B` delivers a nil sender; it does not fall back to `A`.
An ordinary actor request delivers `P` with the requesting actor as sender,
and `Respond` returns there. `RootContext.Request` forwards its message without
selecting an actor-self sender; it is outside this sender-replacement contract.

These request APIs return no delivery error and do not wait for a reply.
For custom-sender requests, supply a nonnil sender and handle replies there;
ordinary actor requests receive replies at the requesting actor.
The reviewed nil-sender receiver guards `Respond` with `Sender() != nil`.
These APIs add no timeout, retry or automatic recovery.

## Ownership and limits

The existing `actor-runtime` slice owns all three public Go entry points in the
[backend manifest](backend-entry-points.json). `Context` exposes its methods
through embedded `senderPart`; the unexported `actorContext` implementation is
not a separate public port.

| Source | Responsibility |
| --- | --- |
| [root_context.go](../../actor/root_context.go) | `RootContext.RequestWithCustomSender` constructs the request before root sender middleware and dispatch. |
| [context.go](../../actor/context.go) | Public `Context` embeds the `senderPart` method contract. |
| [actor_context.go](../../actor/actor_context.go) | `Request` selects `Self()` and `RequestWithCustomSender` selects the explicit sender before sender middleware; `Respond` uses the selected sender. |
| [message_envelope.go](../../actor/message_envelope.go) | `requestEnvelope` retains immediate payload identity, copies headers and replaces the sender. |

Envelope handling is shallow: nested pointer envelopes are not recursively
unwrapped, and value envelopes are treated as raw payloads. The supported wrapped
form here is a nonnil `*MessageEnvelope`. Implicit root-context headers are not
propagated. Header copying does not deep-copy payload objects or make concurrent
caller mutation safe. Remote transport, concurrent mutation, and middleware that
changes payload or sender are outside mapped coverage. These boundaries follow
the existing [request envelope ownership rule](../rules/message-envelope-ownership.md).

## Reviewed evidence

The exact Go declaration
[`TestRequest_Delivery`](../../actor/custom_sender_test.go)
is direct story evidence through real root custom-sender, actor custom-sender
and actor-self request dispatch. Each checks raw payloads, pointer envelopes and
wrapped sender middleware; custom-sender cases also check a wrapped nil sender.
Receiver observations check immediate payload identity, selected sender and
resulting headers. Replies reach the chosen nonnil sender; actor-self cases
complete only after `Respond` reaches the requesting actor. The original
envelope retains payload, sender and headers,
including after sender-middleware header edits.

Delivery is synchronized through channels; deadlines only bound a hung test.
This existing owner-boundary coverage is retained without duplicate tests.
Raw messages with middleware, nested/value envelopes, implicit root headers,
remote transport and concurrent mutation have no mapped execution evidence here.
The shallow handling and root-header boundary above are source-reviewed.

The test was inspected as source; no executed result is claimed here.
Native manifest validation checks metadata, paths, joins and ownership.
Independent candidate validation and ordinary native quality provide separate
acceptance evidence.
