# F6-US1: Request as self or a chosen sender while preserving caller metadata

Feature: [F6 — request envelope preservation](../custom-sender-requests.md).
Status: **current**. Role: actor application developer.

As an actor application developer, I want to send a request as the requesting
actor or with an explicit sender so the receiver can reply there while the
caller retains its original payload, sender and headers.

## Preconditions and flow

1. Prepare a target actor and a raw payload or nonnil `*MessageEnvelope`.
   For custom-sender requests, supply the desired PID, or nil to remove the
   reply address.
   Do not concurrently mutate input headers or shared payload objects.
2. Call `RootContext.RequestWithCustomSender(target, message, sender)` from
   the root, or `Context.RequestWithCustomSender(target, message, sender)`
   during an actor turn, or call `Context.Request(target, message)` to request
   as that actor. The public actor APIs are inherited through `senderPart`.
3. The request keeps the immediate payload, copies wrapped headers and assigns
   the explicit sender or the requesting actor's `Self()` before sender
   middleware.
   Raw payloads start without headers. Explicit nil overrides an existing sender
   rather than retaining it.
4. Sender middleware may edit request headers; the receiver sees those edits
   while the caller's envelope fields and original header map remain unchanged.
5. The receiver observes the payload, sender and headers. With a nonnil sender,
   `Respond` routes the reply to that chosen PID.

Expected outcome: the immediate payload reaches the receiver with the chosen
sender and copied or middleware-edited headers; caller input remains unchanged.

## Failure, recovery and evidence

A nil explicit sender leaves no chosen reply address. The reviewed receiver
replies only when `Sender() != nil`. For custom-sender requests, supply a nonnil
PID when replies are needed and handle replies there. These APIs return no
delivery error, do not wait for the reply and add no timeout, retry or automatic
recovery. Ordinary actor
`Context.Request` selects the requesting actor as sender; `RootContext.Request`
forwards its message without selecting an actor-self sender and is outside
this contract.

Only one nonnil pointer-envelope level is inspected. Value envelopes are raw
payloads, nested envelopes are not recursively unwrapped, and payload objects
remain shared. Implicit root-context headers are not propagated. Remote
transport, concurrent caller mutation and middleware that changes payload or
sender remain outside mapped coverage.

Reviewed against source on 2026-12-28, including merged change `3eba3cfa` (#1568).
The [feature page](../custom-sender-requests.md) records owning source and all three
registered Go APIs. The [story manifest](features.json) maps framework `go`,
`actor/custom_sender_test.go`, exact declaration
`TestRequest_Delivery`, evidence type `direct`. It observes real root and actor
custom-sender plus actor-self raw/wrapped delivery, explicit nil sender,
wrapped middleware header edits, unchanged original fields and replies reaching
the chosen nonnil sender, including the requesting actor for ordinary requests.
Channel synchronization establishes delivery; deadlines only bound hangs.
This is inspected test source, not an execution receipt. Candidate manifest
validation and ordinary native quality remain separate acceptance checks.
