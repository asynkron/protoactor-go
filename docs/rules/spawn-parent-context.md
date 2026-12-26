# Forward spawn parent contexts

Spawn middleware must pass the supplied `SpawnerContext` to the next spawner,
unless it deliberately substitutes another parent. The terminal function must
use that forwarded context rather than capture the root that installed the
middleware. Root copies share the middleware chain, and `RootContext.SpawnNamed`
selects a copied root when Props specifies a guardian override.

The default spawner uses `parentContext.Self()` as the actor's parent, so losing
the context changes supervision routing. Protect this contract at the actor
spawn boundary by observing `Context.Parent()` synchronously in `WithOnInit`.
`actor/root_context_test.go` covers Props overrides with and without middleware,
copied roots, and deliberate middleware parent substitution without sleeps.
