# Actor-instance-owned ReenterAfter continuations

Feature **F14** lets an actor application developer resume future work on the
registering actor instance's mailbox with its original message context, without
running retired-instance callbacks on a replacement. This is background Go
library behavior with no HTTP routes or standalone UI. See the
[current story F14-US1](user-stories/F14-US1.md) and [inventory](README.md).
Reviewed against source on 2026-12-28, including merged `d744806f` (#1450).

## Public API and ownership

Call `Context.ReenterAfter(future, callback)` from an actor turn with a future
created by the actor package. The public method is embedded through `basePart`
in `actor/context.go`; its registered Go port belongs to the existing
`actor-runtime` slice in the [backend manifest](backend-entry-points.json).

- Both pending and already-completed futures queue the actor callback for a
  later mailbox turn. Completion cannot run actor code through an occupied
  Receive turn. The callback receives the future result and error.
- Registration captures the current message/envelope and actor incarnation.
  Dispatch restores the registering message, sender and headers, so Respond
  addresses that original sender. These are captured references, not deep
  snapshots of mutable messages, envelopes or headers.
- At dispatch, the runtime requires a live actor with the same incarnation.
  Once the mailbox begins processing stop or restart, callbacks belonging to
  that instance are discarded, including completions already queued. Merely
  requesting a lifecycle change does not interrupt an active turn.
- A successful replacement at the same PID has a new incarnation. Reusing a
  stopped actor's name also cannot transfer a late callback. Register new work
  on the replacement's own turns; restart does not guarantee replacement if
  cleanup or production fails (see [F11](actor-incarnation-cleanup.md)).

Discarding a continuation does not cancel its future or external work. Manage
timeouts and cancellation separately; [F12](actor-lifetime-context.md) describes
the incarnation lifetime signal. Keep mutable actor state on mailbox turns.
Custom Future implementations are unsupported by this method's concrete future
assertion. Callback errors/panics and remote transport are outside the mapped
behavioral coverage; no recovery or transport guarantee is inferred here.

## Source and independently reviewed evidence

| Source | Responsibility |
| --- | --- |
| [context.go](../../actor/context.go) | Public Context.ReenterAfter contract through embedded basePart. |
| [actor_context.go](../../actor/actor_context.go) | ReenterAfter captures registration context and incarnation; InvokeSystemMessage checks ownership at dispatch. handleStop/handleRestart retire the owner before lifecycle delivery; incarnateActor assigns a fresh identity. |
| [messages.go](../../actor/messages.go) | Internal continuation carries message, callback and incarnation. |
| [future.go](../../actor/future.go) | continueWith registers pending completion or forwards an already-completed result to the enqueue closure. |

These exact framework `go` declarations in
[reenter_after_lifetime_test.go](../../actor/reenter_after_lifetime_test.go)
provide direct story coverage:

| Declaration | Observable contract |
| --- | --- |
| TestReenterAfterLiveFuture | Pending and already-completed futures each yield one later callback with the original message, sender, header, result and response routing. |
| TestReenterAfterLiveCallbackWaitsForMailbox | Completing a pending future cannot bypass an occupied Receive turn; registration context is retained after release. |
| TestReenterAfterLateReplyAfterRestart | Delayed completion after same-PID replacement invokes no old callback; fresh replacement work succeeds. |
| TestReenterAfterQueuedAcrossRestart | A queued completion cannot outlive its registering instance; fresh replacement work succeeds. |
| TestReenterAfterQueuedAcrossStop | A queued completion invokes no callback after termination. |
| TestReenterAfterLateReplyAfterPIDReuse | Name reuse does not transfer a stopped owner's callback; fresh work succeeds. |
| TestReenterAfterCompletionDuringTeardown | Child-blocked stop/restart rejects completion during teardown; fresh work succeeds after replacement. |

The tests use handshakes, FIFO mailbox barriers and a manual clock. Deadlines
bound hangs rather than assert product speed. Their independent owner-boundary
contracts are retained; no duplicate tests are needed. This is inspected source,
not an execution receipt. Custom futures, callback errors/panics, concurrent
caller mutation and remote transport remain unmapped. Native structural
validation checks metadata, paths, joins and ownership only; independent
candidate validation and ordinary native quality remain separate checks.
