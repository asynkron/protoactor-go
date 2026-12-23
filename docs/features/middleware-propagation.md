# Reusable child Props with middleware propagation

Feature **F2** enables an actor application developer to reuse child Props while
receiving replies and applying configured propagation without accumulating
callbacks. It is background Go library behavior, with no HTTP routes or
standalone UI. The current story is [F2-US1](user-stories/F2-US1.md).
See the [inventory](README.md) for the manifests and identity policy.

Reviewed against source on 2026-12-23, including merged change `57e88ae6`.

## Configure and register

Create a propagator with `propagator.New()`. Configure it using
`WithSpawnMiddleware`, `WithSenderMiddleware`, `WithReceiverMiddleware` or
`WithContextDecorator`. Configure it before spawning; concurrent configuration
is not established as safe.

Register `propagation.SpawnMiddleware` through
`actor.NewRootContext(system, nil).WithSpawnMiddleware(propagation.SpawnMiddleware)`.
Spawn the parent through that root context. Use `WithItselfForwarded()` when
propagation must continue through descendant spawns. Registration alone applies
the configured chains to the actor spawned through that context; recursive
propagation is opt-in.

When that parent repeatedly spawns children using the same `*actor.Props`,
configured propagation clones the supplied Props, attaches middleware and
decorators to the clone, and passes the clone to the next spawner. The original
Props can subsequently be spawned through a plain root without acquiring the
propagated receiver callbacks.

## Source ownership and limits

- [MiddlewarePropagator](../../actor/middleware/propagator/middlewarepropagation.go)
  owns configuration and `SpawnMiddleware`. An empty configuration delegates
  the original Props unchanged. Configured propagation returns the next
  spawner's PID and error without retry.
- [Props.Clone and options](../../actor/props_opts.go) copy the Props value and
  clamp middleware, decorator and onInit slice capacities so later appends do
  not change the original slices. This is not a deep copy of actor instances,
  closure state, or arbitrary shared data.
- [RootContext.WithSpawnMiddleware](../../actor/root_context.go) registers the
  root spawning chain. The backend manifest records the public Go entry points
  under the middleware-propagator and actor-runtime slice owners.

If descendants lack propagation, check registration and `WithItselfForwarded`.
Correct errors in the failing middleware or spawner at their owner; the
propagator adds no recovery or retry policy.

## Reviewed evidence

Both references are in
[middlewarepropagation_test.go](../../actor/middleware/propagator/middlewarepropagation_test.go).
They were inspected as source; no execution result is claimed here.

| Test declaration | Evidence | Supported observation |
| --- | --- | --- |
| TestPropagator_SharedPropsDoesNotAmplify | direct | 25 sequential children spawned from shared Props reply ok; spawn and string receiver callbacks remain one per child; later plain-root reuse replies without inherited receiver callbacks. |
| TestPropagator_EmptyFastPath | direct | An actor spawned through an empty registered propagator replies ok. |

The empty test does not assert pointer identity; unchanged delegation is
source-reviewed. The selected coverage does not establish concurrent mutation
safety, arbitrary deep descendant propagation, sender middleware or decorator
variants, error paths, or deep-copy isolation. Callback counts in the shared
Props scenario enforce the observable no-amplification contract. Request/reply
completion and stop futures synchronize the scenario; deadlines bound hangs.
No new or duplicate test is needed for this documentation change.

Native manifest validation checks structure, paths, joins and ownership.
Source review establishes the documented API behavior; test-source review
identifies coverage. Faktorial's independent candidate validation and ordinary
native quality provide separate acceptance evidence.
