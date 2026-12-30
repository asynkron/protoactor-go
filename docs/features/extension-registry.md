# Generated-ID extension registry

Feature **F19** lets an actor application developer register and retrieve the
original extension instances even when generated IDs exceed the former fixed
100-slot capacity. This is background Go library behavior with no HTTP routes
or standalone UI. Its current story is [F19-US1](user-stories/F19-US1.md); see
the [inventory](README.md).

Reviewed against source on 2026-12-30, including merged change `86d499f3` (#1626).

## Registration and lookup

Create a collection with `extensions.NewExtensions()`. Allocate an ID with
`extensions.NextExtensionID()` and implement `Extension.ExtensionID()` to return
the intended stable ID for the instance. `Extensions.Register(instance)` stores
that instance under its ID; `Extensions.Get(id)` returns the original instance.

- Generated IDs beyond the former capacity are valid map keys; there is no
  fixed 100-slot registry limit.
- An unregistered ID returns nil. Allocating an ID alone does not register it.
- Registering another instance with the same ID replaces the previous value;
  another registration in the collection remains unchanged.
- Each collection owns its registrations. The same ID can refer to distinct
  instances in different collections.
- A collection supports concurrent registration and lookup through its locks.
  This does not synchronize mutable state inside the returned extensions.

Callers handle nil by registering the intended instance or correcting the ID
and looking up again. Replacement has no collision error, rollback or automatic
retry. Keep allocated IDs rather than assuming a particular allocator start.

## Ownership and limits

[extensions/extensions.go](../../extensions/extensions.go) is the dedicated
owner of ID allocation, collection construction, registration and lookup. The
[backend manifest](backend-entry-points.json) registers its public Go ports
`NewExtensions`, `NextExtensionID`, `Extensions.Get` and `Extensions.Register`
under slice `extensions`, rooted at `extensions` with that source file as module.
There are no additional component relationships mapped in this bounded feature.

`NextExtensionID` uses a process-wide atomic int32 allocator. Removing the old
registry capacity does not promise inexhaustible IDs or allocator wraparound
safety. A collection must not be copied after first use.

`Register` calls the extension-supplied `ExtensionID()` before acquiring its
write lock, so that callback may read the registry. Callback behavior and
extension contents remain the caller's responsibility. This registry contract
is separate from actor-context extension lifetime and cleanup behavior.

## Reviewed evidence

The following exact Go declarations in
[extensions/extensions_test.go](../../extensions/extensions_test.go) were
inspected as source:

| Declaration | Evidence | Supported behavior |
| --- | --- | --- |
| `TestExtensionsGeneratedIDsBeyondFormerCapacity` | direct | Allocates 105 IDs without resetting allocator state; checks original instance identity beyond the former capacity, nil miss, replacement, unaffected registration and collection isolation. |
| `TestExtensionsConcurrentRegistrationAndLookup` | direct | Starts workers with a channel, joins them, and checks repeated registration/lookup identity alongside a stable registration and final lookups. IDs are allocated before workers start. |
| `TestExtensionsIDCallbackCanReadRegistry` | technical | Reads an existing registration inside the ID callback and retrieves the newly registered instance, supporting callback execution outside the write lock. |

These tests protect distinct outcomes with explicit synchronization and no
elapsed-speed assertions; no duplicate tests or test deletions are needed.
Source inspection is not an execution receipt or a race-detector result.
Actor-system integration, concurrent ID allocation and allocator wraparound
remain outside mapped coverage. No-copy and mutable-content limits are
source-reviewed constraints. Structural manifest validation and verifier-owned
quality execution establish separate claims.
