# Future completion publication

Feature **F20** lets a synchronous PipeTo recipient read its source Future's
winning result without circular waiting. This is background Go library behavior
with no HTTP routes or standalone UI. Its current story is
[F20-US1](user-stories/F20-US1.md); see the [inventory](README.md).

Reviewed against source on 2026-12-31, including merged change `ee7a4a8e` (#1640).

## Result availability and delivery

Create a package Future with `actor.NewFuture(system, timeout)`, obtain its
response PID with `Future.PID`, and register recipients with `Future.PipeTo`.
A negative timeout disables the timer. A normal reply resolves the payload;
a dead-letter response resolves `ErrDeadLetter`, and an elapsed timeout resolves
`ErrTimeout`. PipeTo sends the payload on success or the error on failure.

For recipients registered while pending, the package publishes completion before
sending to them. A recipient using `NewSynchronizedDispatcher` can execute inline
on the completing goroutine and call `Result` and `Wait` on that same Future.
The recipient receives the winning payload or error and can read the matching
result/error without waiting on its own return. PipeTo after completion also
forwards the stored result or error.

`Result` waits for result availability and returns the payload/error. `Wait`
uses Result and returns its error. Neither joins PipeTo recipient processing or
completion callbacks. Observe a recipient explicitly when delivery matters;
do not use Wait as a delivery barrier. There is no global recipient ordering
guarantee, and this feature does not impose package internals on custom Future
implementations.

On timeout or dead letter, callers handle the returned error and decide whether
to issue a new request with a new Future. Completion does not automatically retry
or replay the request, or cancel work at the recipient.

## Ownership and limits

[actor/future.go](../../actor/future.go) owns Future, NewFuture and the concrete
completion process. The [backend manifest](backend-entry-points.json) registers
NewFuture and Future.PID, Future.PipeTo, Future.Result and Future.Wait under the
existing actor-runtime slice (root `actor`, module `actor/root_context.go`).
No additional component relationships are mapped in this bounded feature.

`futureProcess.complete` selects a single winning result/error, stops the timer,
removes the registry entry and records completion metrics before publishing the
done state and waking readers. Pending pipes and captured continuations execute
outside the completion lock after publication. This source ordering does not
promise that callbacks or recipients have finished when Result returns.

The existing [completion rule](../rules/future-completion-publication.md) records
the prevention guidance. [F14](reenter-after.md) retains the separate
actor-incarnation ownership of ReenterAfter continuations. Reply metadata and
context-aware waits are outside this feature's reviewed behavior.

## Reviewed evidence

The following exact Go declarations in
[actor/future_test.go](../../actor/future_test.go) were inspected as source:

| Declaration | Evidence | Supported behavior |
| --- | --- | --- |
| `TestFuture_PipeTo_SynchronousRecipientReadsSource` | direct | Pending and late payload/dead-letter cases use real synchronized actors; recipients observe the piped message and matching Result and Wait outcomes, and the sending goroutine finishes. |
| `TestFuture_PipeTo_TimeoutSendsError` | direct | A recipient channel explicitly observes ErrTimeout, then Wait returns ErrTimeout independently of recipient processing. |

These tests observe the production actor boundary without sleeps or elapsed-speed
assertions; deadlines only bound hangs. They protect distinct outcomes and need
no duplicate tests or deletions. This is test-source evidence, not execution or
race-detector receipts. Callback completion, competing replies, metadata,
metrics, remote transport and global recipient ordering remain outside mapped
coverage. Structural manifest validation and native quality establish separate
claims.
