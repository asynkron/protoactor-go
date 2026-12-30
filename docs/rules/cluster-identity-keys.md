# Preserve cluster identity components in keys

A cluster identity is the ordered pair of kind and identity. Both strings can
contain separators. Use a comparable private pair or an unambiguous encoding
for activation/cache indexes, including reverse indexes used for termination.
Do not use the public slash-formatted `ClusterIdentity.AsKey()` or diagnostic
text as an equality key. Keep public display and wire formats stable when
repairing a private index.

When consuming the public combined `kind/identity` form, split at the first
slash and check that it exists before using the components. Preserve the entire
identity suffix, including further slashes, and retain delimiter-present empty
components. `Rendezvous.GetByIdentity` returns the empty-address sentinel when
the delimiter is missing. `TestRendezvousGetByIdentity` protects this boundary
for native and .NET-compatible routing; `TestDotNetRendezvousPlacement` checks
that combined lookups preserve the suffix passed to placement.

Protect the behavior through actor replies for colliding display strings,
repeated lookup and independent reactivation after termination. A key-format
assertion alone cannot establish that placement routes to the requested kind.
`TestPlacementIdentityIsolation` in
[recovery_test.go](../../cluster/identitylookup/disthash/recovery_test.go)
owns this regression. The [comparison](../cluster/placement-dotnet.md) records
the defect and compatibility boundary for fk306.
