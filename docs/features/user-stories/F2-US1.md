# F2-US1: Reuse child Props without cumulative propagation

Feature: [F2 — reusable child Props with middleware propagation](../middleware-propagation.md).
Status: **current**. Role: actor application developer.

As an actor application developer, I want to repeatedly spawn children from the
same Props while forwarding configured middleware, so children continue replying
without cumulative callbacks or mutation of the reusable configuration.
Root spawning must also preserve the selected parent and guardian unless
middleware deliberately substitutes another parent context.

## Preconditions and flow

1. Create an ActorSystem, reusable child Props, and a propagator configured
   before spawning.
2. Enable `WithItselfForwarded` when descendants must propagate.
3. Register the propagator's `SpawnMiddleware` through
   `RootContext.WithSpawnMiddleware` and spawn a parent.
4. Have the parent spawn children repeatedly from the same Props and request
   replies. Configured propagation attaches chains to a clone for each spawn.
5. Reuse the original Props through a plain root without inherited receiver
   callbacks.

Expected outcome: child requests reply, configured callbacks do not accumulate,
and the original Props remains reusable. With no propagation configured, the
next spawner receives the original Props unchanged.

## Root parent variants

- `RootContext.SpawnNamed` selects the spawning root before middleware runs,
  or a shallow root copy when Props specifies `actor.WithGuardian`. The Props
  guardian overrides a root guardian with or without middleware.
- `RootContext.Copy` shares the middleware chain. Configuring the copy through
  `RootContext.WithGuardian` makes spawning use the copy's selected parent,
  while the original root keeps its own guardian.
- Middleware forwards the supplied `SpawnerContext` to the next spawner. The
  terminal root spawner uses that context; deliberate middleware substitution
  selects the replacement parent even when Props selected another guardian.

The propagator forwards the supplied parent in both empty and configured paths;
its Props reuse and opt-in descendant behavior remain unchanged.

## Failure, recovery and evidence

Spawner errors pass through without retry. If descendants are missing
propagation, check the root registration and `WithItselfForwarded`; fix errors
at the middleware or spawner owner before retrying. Props cloning isolates
later slice appends, not actor state or concurrent configuration.

The [feature page](../middleware-propagation.md) names the owning source,
registration APIs, and coverage gaps. The machine-readable
[story inventory](features.json) maps exact Go declarations
`TestPropagator_SharedPropsDoesNotAmplify` and `TestPropagator_EmptyFastPath`
to direct story evidence. It separately maps `TestRootSpawnPreservesPropsGuardian`,
`TestRootSpawnMiddlewareUsesCopiedRoot` and `TestRootSpawnMiddlewareCanReplaceParent`
in `actor/root_context_test.go` to direct parent-selection evidence. These tests
observe `Context.Parent()` synchronously through `WithOnInit`; they do not prove
later failure/restart routing or propagator-specific end-to-end guardian behavior.
All five are inspected source references, not execution receipts;
ordinary native quality and candidate manifest validation remain
independent acceptance checks.
