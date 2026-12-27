# Actor incarnation resource cleanup

Feature **F11** lets an actor application developer release resources belonging
to each actor incarnation, even when its PID survives a restart. This is
background Go library behavior with no HTTP routes or standalone UI. See the
[current story F11-US1](user-stories/F11-US1.md) and [inventory](README.md).
Reviewed against source on 2026-12-27, including `f99e1576` (#1528).

## Public APIs and lifecycle

Return an actor implementing `io.Closer` from `actor.PropsFromProducer`. Spawn
with `RootContext.SpawnNamed`; request final stop with `RootContext.Stop`.
These public Go ports belong to the existing `actor-runtime` slice in the
[backend manifest](backend-entry-points.json). Restart is driven by supervision;
private `closeActor` is not a public port. This result is separate from
[F5's supervision retry policy](supervision-retries.md).

- Restart cancels the old lifetime, delivers `Restarting`, stops children and
  waits for their termination before attempting `Close`. Successful cleanup
  precedes replacement production. A successfully produced replacement resets
  the cleanup guard, receives a fresh lifetime and then `Started`.
- Final stop cancels lifetime, delivers `Stopping` and waits for children.
  The process is removed from the registry; `Stopped` is delivered before
  cleanup. Watchers and parent are notified as termination completes.
- Cleanup is marked attempted before user code runs. Each produced incarnation
  receives at most one attempt, including Close errors/panics, repeated teardown
  and failed replacement production. Actors without `io.Closer` retain the
  ordinary lifecycle without a Close callback.
- A Close error or panic during restart is logged and terminates the actor
  without replacement. Final-stop cleanup errors are logged; a failed Close is
  not automatically retried, and cleanup failure still permits watcher notification.

Close runs synchronously on the actor mailbox. It must not wait for work on
that mailbox: blocking cleanup can deadlock teardown and delay termination.
The framework guarantees the attempt and ordering, not successful external
resource release. Application code must repair or release failed resources
before explicitly spawning another actor. Replacement producer failure follows
supervision without closing the old incarnation again.

## Source and independently reviewed evidence

| Source | Responsibility |
| --- | --- |
| [actor_context.go](../../actor/actor_context.go) | Child completion, lifetime cancellation, restart/final-stop ordering and attempted-before-call guard. |
| [props_opts.go](../../actor/props_opts.go) | `PropsFromProducer` configures initial and replacement production. |
| [root_context.go](../../actor/root_context.go) | Public spawning and stop requests; Stop requests teardown rather than waiting for its completion. |

The following exact Go declarations in
[supervision_lifecycle_test.go](../../actor/supervision_lifecycle_test.go) are
direct story evidence inspected at the real mailbox boundary:

- `TestActorCleanupOrdering`: child completion before Close, Close before
  replacement, fresh replacement lifetime, Stopped before final cleanup,
  non-Closer behavior and late messages without duplicate teardown.
- `TestActorCleanupFailureStopsWithoutReplacement`: Close errors and panics,
  watcher termination, registry removal, error logging, no replacement and no retry.
- `TestActorCleanupReplacementProducerFailure`: failed replacement production
  does not close the old incarnation twice; a later replacement has its own cleanup.

These tests use controlled dispatch, not sleeps or elapsed-speed assertions.
Their counters observe the public cleanup/producer callbacks and intentional
once-per-incarnation contract. Retain them without duplicate tests. No execution
receipt is claimed. Concurrent teardown, blocking cleanup, real external-resource
effects and final-stop Close failure logging are outside this mapped coverage.
The existing [cleanup rule](../rules/actor-incarnation-cleanup.md) records the
implementation constraint. Native structural validation checks metadata, paths,
joins and ownership; independent candidate validation and ordinary native quality
provide separate acceptance evidence.
