# Reusable child Props with middleware propagation

Feature **F2** enables an actor application developer to reuse child Props while
receiving replies and applying configured propagation without accumulating
callbacks. It is background Go library behavior, with no HTTP routes or
standalone UI. The current story is [F2-US1](user-stories/F2-US1.md).
See the [inventory](README.md) for the manifests and identity policy.

Reviewed against source on 2026-12-27, including merged changes `57e88ae6`
and `b87be054` (#1525).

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

## Preserve the selected root parent

`RootContext.SpawnNamed` selects the parent context before running middleware.
Normally it uses the spawning root. A Props `actor.WithGuardian` option takes
precedence over `RootContext.WithGuardian`: spawning uses a shallow root copy
carrying the Props guardian, with or without root spawn middleware.

Middleware forwards the supplied `SpawnerContext` to the next spawner, and the
terminal root spawner uses that forwarded context. `RootContext.Copy()` shares
the middleware chain, so a copy configured with its own guardian must use the
copy's selected parent rather than the root that installed the chain. Middleware
may deliberately pass a replacement parent context; that replacement determines
the final parent even when Props selected a guardian override. The default
spawner derives the actor's parent from the forwarded context's `Self()`.

The propagator forwards this parent unchanged in both its empty and configured
paths. Props cloning and opt-in descendant propagation remain as described above.
See the [spawn parent rule](../rules/spawn-parent-context.md).

## Source ownership and limits

- [MiddlewarePropagator](../../actor/middleware/propagator/middlewarepropagation.go)
  owns configuration and `SpawnMiddleware`. An empty configuration delegates
  the original Props unchanged. Configured propagation returns the next
  spawner's PID and error without retry.
- [Props.Clone and options](../../actor/props_opts.go) copy the Props value and
  clamp middleware, decorator and onInit slice capacities so later appends do
  not change the original slices. This is not a deep copy of actor instances,
  closure state, or arbitrary shared data.
- [RootContext](../../actor/root_context.go) owns parent selection in `SpawnNamed`,
  shallow `Copy`, root `WithGuardian`, and the forwarding terminal function in
  `WithSpawnMiddleware`. Props `WithGuardian` is defined in
  [Props options](../../actor/props_opts.go).
  The backend manifest records the public Go entry points
  under the middleware-propagator and actor-runtime slice owners.

If descendants lack propagation, check registration and `WithItselfForwarded`.
Correct errors in the failing middleware or spawner at their owner; the
propagator adds no recovery or retry policy.

## Reviewed evidence

The propagation references are in
[middlewarepropagation_test.go](../../actor/middleware/propagator/middlewarepropagation_test.go).
They were inspected as source; no execution result is claimed here.

| Test declaration | Evidence | Supported observation |
| --- | --- | --- |
| TestPropagator_SharedPropsDoesNotAmplify | direct | 25 sequential children spawned from shared Props reply ok; spawn and string receiver callbacks remain one per child; later plain-root reuse replies without inherited receiver callbacks. |
| TestPropagator_EmptyFastPath | direct | An actor spawned through an empty registered propagator replies ok. |

The parent-selection references are in
[root_context_test.go](../../actor/root_context_test.go), also inspected as source:

| Test declaration | Evidence | Supported observation |
| --- | --- | --- |
| TestRootSpawnPreservesPropsGuardian | direct | Props guardian selection, including override of another root guardian, with and without forwarding middleware. |
| TestRootSpawnMiddlewareUsesCopiedRoot | direct | A copied root sharing middleware uses its own guardian parent; the original root keeps its own. |
| TestRootSpawnMiddlewareCanReplaceParent | direct | Deliberate middleware replacement determines the parent despite a Props guardian override. |

These three tests observe `Context.Parent()` synchronously through `WithOnInit`,
without sleeps or dispatch-order assumptions. They establish the spawn parent
boundary, not a later failure/restart lifecycle or propagator-specific
end-to-end guardian behavior.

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
