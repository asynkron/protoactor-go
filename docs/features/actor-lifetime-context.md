# Actor instance lifetime context

Feature **F12** lets an actor application developer signal incarnation-bound
background work to stop when that actor instance stops or restarts. This is
background Go library behavior with no HTTP routes or standalone UI. See the
[current story F12-US1](user-stories/F12-US1.md), [inventory](README.md) and
the owning [actor lifetime guide](../../actor/lifetime_context.md).
Reviewed against source on 2026-12-27, including merged `6958f018` and the later
cleanup behavior in `f99e1576`.

## Public API and lifecycle

Call `actor.LifetimeContext(ctx)` on an actor turn, usually on each `Started`.
Pass the returned standard Go `context.Context` to workers. Only that returned
context is safe to share concurrently; actor Context and mutable actor state
remain confined to the mailbox. The public `LifetimeContext` Go port belongs
to the existing `actor-runtime` slice in the [backend manifest](backend-entry-points.json).

- A fresh lifetime exists before `Started`. Stop and restart requests do not
  interrupt an active turn. When the mailbox processes Stop or Restart, it
  cancels the old lifetime before delivering `Stopping` or `Restarting` and
  before requesting child shutdown. The lifetime remains canceled through
  child shutdown and final `Stopped`.
- Stop retains system-message priority. Poison passes through the user queue
  before requesting Stop, so preceding user messages still see a live lifetime.
- A successfully produced replacement at the same PID receives a distinct,
  live lifetime before its `Started`. An old captured context stays canceled;
  it never switches to the replacement. Children must finish stopping before
  replacement. Cleanup failure can prevent replacement, as described by
  [F11](actor-incarnation-cleanup.md); a restart request is not a promise of one.
- Decorators that forward `Get`, including an embedded actor Context, retain
  access. Nil or custom contexts without runtime support return
  `context.Background()`, which has no cancellation signal.
- Runtime lifetimes have no deadline or message-specific values. Derive a
  worker context for a timeout or values and release its cancel function.

Cancellation is a signal, not worker joining or the `io.Closer` cleanup in F11.
Workers must observe it and exit cooperatively; applications own any joining.
Do not block the mailbox waiting for work that needs the same mailbox.

## Source and independently reviewed evidence

| Source | Responsibility |
| --- | --- |
| [lifetime_context.go](../../actor/lifetime_context.go) | `LifetimeContext`, incarnation-specific standard context, cancellation and Background fallback. |
| [actor_context.go](../../actor/actor_context.go) | `incarnateActor`, `handleStop`, `handleRestart`, `tryRestartOrTerminate`, `restart` and `Get` own creation, lifecycle ordering, child completion, replacement and extension forwarding. |

The following exact framework `go` declarations are direct story evidence in
[lifetime_context_test.go](../../actor/lifetime_context_test.go):

- `TestLifetimeContextStopAndPoison`: active-turn non-interruption, Stop versus
  queued Poison ordering, worker exit, cancellation before lifecycle delivery
  and the same canceled context through finalization.
- `TestLifetimeContextPhase1Restart`: repeated replacement at the same PID,
  distinct live contexts, old worker exit and suppression of stale reentry.
- `TestLifetimeContextCancelsBeforeChildShutdown`: worker exit while a child is
  held in Stopping, no early replacement, then a live replacement after release.
- `TestLifetimeContextWithoutRuntimeSupport`: nil and unsupported custom
  contexts return Background with nil Done and no error.

`ExampleLifetimeContext` in
[lifetime_context_example_test.go](../../actor/lifetime_context_example_test.go)
directly demonstrates capturing on Started, passing only the standard context
to a worker and observing its exit after stop. The application explicitly waits
for that worker; cancellation itself does not join it.

The lifecycle tests synchronize through channels, controlled dispatch and
barriers rather than sleeps or elapsed-speed assertions. Retain their independent
observable contracts without adding duplicate tests. No execution result is
claimed. Resume supervision, derived deadlines/values, arbitrary custom decorator
implementations and application worker-joining policies are not established by
these mapped tests. The owning guide discusses resume and reentry more broadly;
this inventory does not extend its mapped evidence to every such scenario.
Native structural validation proves metadata, paths, joins and ownership only.
Independent candidate validation and ordinary native quality remain separate
acceptance checks.
