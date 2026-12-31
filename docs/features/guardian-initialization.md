# Shared guardian initialization

Feature **F21** lets actor application developers resolve one fully initialized
registered guardian for a shared strategy under competing first lookups, without
orphan guardian registrations. This is background Go library behavior with no
HTTP routes or standalone UI. Its current story is
[F21-US1](user-stories/F21-US1.md); see the [inventory](README.md).

Reviewed against source on 2026-12-31, including merged change `307a80cb` (#1633).

## Lookup and ownership

Configure a root with `RootContext.WithGuardian(strategy)` before concurrent
use. `RootContext.Self` lazily resolves that strategy's guardian in the root's
ActorSystem. Competing cold lookups for the same strategy value return the same
guardian PID after process registration and PID initialization finish. A later
warm lookup reuses it. Creation must not leave losing guardian processes
registered. Strategy values must be comparable because they are registry keys.

Distinct strategies in one ActorSystem retain distinct guardians. The same
strategy used in another ActorSystem has independent registered process
ownership. Local PID strings can coincide across ActorSystems; equal strings
alone do not establish shared ownership. Configure roots before sharing them;
this lookup guarantee does not cover concurrent mutation of root configuration.

`WithGuardian` on Props selects a guardian strategy during
`RootContext.SpawnNamed`. Props precedence and forwarding the selected root
through spawn middleware belong to [F2](middleware-propagation.md), whose
parent-selection contract remains separate from cold guardian creation.

Without a configured guardian, `RootContext.Self` returns nil. If process
registration reports failure, the implementation logs an error and still caches
and returns the constructed PID. Lookup exposes no registration-error result or
automatic retry; diagnose that error rather than treating a returned PID as
confirmation of registration. The successful-registration outcome documented
here does not extend to that exceptional path.

## Source and public entry points

[actor/guardian.go](../../actor/guardian.go) owns lazy creation and publication.
It rechecks for an existing guardian before creating one and initializes its PID
after registration, before publishing it. Warm reads use the stored guardian.
The [existing ownership rule](../rules/singleton-ownership.md#guardian-initialization)
records the prevention guidance.

[actor/root_context.go](../../actor/root_context.go) owns
`RootContext.WithGuardian`, `RootContext.Self` and `RootContext.SpawnNamed`;
[actor/props_opts.go](../../actor/props_opts.go) owns `WithGuardian` for Props.
The [backend manifest](backend-entry-points.json) registers these public Go ports
under the existing actor-runtime slice (root `actor`, module
`actor/root_context.go`). No additional component relationships are mapped.

## Reviewed evidence and limits

These exact Go declarations in
[actor/guardian_test.go](../../actor/guardian_test.go) were inspected as source:

| Declaration | Evidence | Supported behavior |
| --- | --- | --- |
| `TestGuardianConcurrentColdLookup` | direct | Channels force two initial misses; cold and warm PIDs match, the real registered process has its PID and strategy initialized, and only one guardian remains registered. |
| `TestGuardianRegistryIsolation` | direct | Distinct strategies retain distinct guardians and registry counts; another ActorSystem owns a distinct registered process even if local PID strings coincide. |

The controlled registry delegates storage to the production map and does not
simulate guardian creation or process registration. These tests protect distinct
ownership outcomes without sleeps or repeated scheduling races; no duplicate
test is needed.

Adjacent declarations `TestRootSpawnPreservesPropsGuardian`,
`TestRootSpawnMiddlewareUsesCopiedRoot` and
`TestRootSpawnMiddlewareCanReplaceParent` in
[actor/root_context_test.go](../../actor/root_context_test.go) inspect selected
parents synchronously through WithOnInit. They cover F2 parent forwarding, not
competing cold creation or later failure/restart routing, and are not mapped as
direct F21 evidence.

This is source and test-source inspection, not execution or race-detector
evidence. Registration-error recovery, concurrent root mutation, later
failure/restart routing and remote behavior remain outside mapped coverage.
Structural manifest validation and native quality establish separate claims.
