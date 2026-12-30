# Rendezvous combined identity lookup

Feature **F18** lets an actor application developer look up a member address
from a combined `kind/identity` string and handle an empty address when the
delimiter is absent or no member hosts the kind. This is background Go library
behavior with no HTTP routes or standalone UI. The current story is
[F18-US1](user-stories/F18-US1.md); see the [inventory](README.md).

Reviewed against source on 2026-12-30, including merged change `a9fe0104` (#1617).

## Lookup behavior

Construct a router with `cluster.NewRendezvous()` for native placement or
`cluster.NewDotNetRendezvous()` for the existing .NET-compatible placement mode.
Supply the routing snapshot through `Rendezvous.UpdateMembers(members)` and call
`Rendezvous.GetByIdentity(combined)`:

- A missing slash, including an empty input or `echo`, returns `""` without
  indexing missing components or performing placement.
- The first slash separates kind from identity. `echo/alpha/beta` looks up
  kind `echo` and the complete identity `alpha/beta` through
  `Rendezvous.GetByClusterIdentity`.
- Delimiter-present empty components remain valid inputs: `echo/`, `/alpha`
  and `/` pass an empty identity, kind or both to placement. An empty kind
  requires a member advertising that kind to yield an address.
- An empty router or a kind with no hosting member returns `""`. Successful
  selection returns the owning member's address under the chosen placement mode.

The caller handles the empty-address sentinel. Correct a delimiter-free input,
or update the member snapshot when a host becomes available, then call again.
The router does not add retries or validate identity content beyond locating
the delimiter. Native and compatible modes retain their own placement behavior;
they need not choose the same host.

## Ownership and limits

[cluster/rendezvous.go](../../cluster/rendezvous.go) owns both constructors,
membership replacement, combined lookup and structured address lookup. These
public Go entry points belong to `cluster-round-robin` in the
[backend manifest](backend-entry-points.json). That published slice ID owns the
`cluster` root; it is reused because canonical slice roots must be unique.

The combined format cannot independently represent a slash inside the kind:
use the structured API when kind and identity must be supplied separately.
This parsing contract is distinct from private activation/cache equality keys;
see the [identity-key rule](../rules/cluster-identity-keys.md). No activation,
transport, live cluster convergence or cross-language execution is established
by this inventory entry.

## Reviewed evidence

In [cluster/rendezvous_test.go](../../cluster/rendezvous_test.go),
`TestRendezvousGetByIdentity` is direct story evidence. Literal expected
addresses and empty strings cover delimiter-free inputs, unknown kinds, normal
and slash-containing identities, and delimiter-present empty components in
empty and populated routers for both constructors. The populated fixture has
one host, so those address assertions alone cannot detect suffix truncation.

`TestDotNetRendezvousPlacement` is technical supporting evidence. It checks
fixed native/compatible placement expectations for `alpha` with two hosts,
compares combined lookup to structured lookup for full multi-slash suffixes
in both modes, and checks compatible placement after host removal. That API
equivalence supports suffix forwarding; it is not an independent proof of the
complete hashing algorithm or cross-language execution.

Both declarations are deterministic source-reviewed coverage without timing
assertions. No duplicate test is needed. No execution result is claimed here.
Concurrent membership changes, exhaustive hashing compatibility and end-to-end
activation/delivery remain unmapped. Source inspection, test-source evidence,
native structural manifest validation and verifier-owned quality execution
establish separate claims.
