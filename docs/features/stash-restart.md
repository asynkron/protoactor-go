# Restart stash envelope preservation

Feature **F15** lets an actor application developer process deferred messages
after a successful restart with their original payload, sender and headers, so
replies reach the original requester. This is background Go library behavior
with no HTTP routes or standalone UI. See the [current story F15-US1](user-stories/F15-US1.md)
and [inventory](README.md). Reviewed against source on 2026-12-29, including
merged change `945d0906` (#1599).

## Public API and ownership

Call `Context.Stash()` while handling the message to defer. The public method
is embedded through `basePart` in [context.go](../../actor/context.go). Its Go
port `actor-runtime:go:Context.Stash:Context.Stash` belongs to the existing
`actor-runtime` slice in the [backend manifest](backend-entry-points.json).

- Stash pushes the current `messageOrEnvelope` onto a stack. Raw payloads,
  including nil, retain their values; an envelope retains its payload, sender
  and headers for replay.
- After children have stopped, a successful restart closes the old actor and
  creates its replacement. The replacement receives `Started` before the runtime
  pops stashed messages last-in, first-out through user-message invocation.
- Replay restores the message context. A request with a sender can use `Respond`
  to reply to that original requester. Raw messages need not have a sender.
- Stash retains references rather than deep snapshots of mutable messages,
  envelopes or headers. Keep them stable until replay; mutation isolation and
  concurrent caller mutation are not guaranteed.

Replay depends on successful restart: cleanup failure stops the actor instead
of replaying, and replacement production must succeed. See
[incarnation cleanup](actor-incarnation-cleanup.md). Stash is in-memory deferred
work, not durable persistence or remote redelivery. Handle cleanup/production
failures separately; this slice establishes no automatic recovery from them.

## Source and independently reviewed evidence

| Source | Responsibility |
| --- | --- |
| [context.go](../../actor/context.go) | Public Context embeds basePart.Stash; documents retained context and replay order. |
| [actor_context.go](../../actor/actor_context.go) | Stash pushes messageOrEnvelope; tryRestartOrTerminate waits for children; restart closes/incarnates, invokes Started, then pops the stash; Respond uses Sender. |

The framework `go` declaration
`TestStash_RestartPreservesMessageContext` in
[stashing_test.go](../../actor/stashing_test.go) directly observes these story outcomes:

1. The first instance defers an enveloped request, a raw payload and nil.
2. The replacement receives Started before replay observes nil, raw and request
   in reverse stash order.
3. The request keeps its original sender and request-id header, and Respond
   delivers the reply to the requester.
4. Both direct delivery and pass-through receiver middleware preserve those outcomes.

The test drives real actor mailboxes with `parityDispatcher`, draining stashing
before posting the higher-priority system restart. It has independent observable
expectations and needs no duplicate test. This is inspected source, not a test
execution receipt. Cleanup-failure behavior is source-reviewed here; concurrent
mutation, arbitrary middleware changes, replay-time failures, remote delivery and
persistence have no mapped behavior coverage. Native manifest validation checks
metadata, paths, joins and ownership only. Candidate validation and ordinary
native quality provide separate acceptance evidence.
