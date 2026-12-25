# ADR 0009: Run pinned .NET cluster acceptance in canonical quality

Status: accepted

## Context

The supported `NewDotNetCompatible` lookup has real request/failover tests, but
the `dotnet` build tag excludes them from root quality. Wire vectors cannot
establish that a real peer reactivates an identity after host loss. fk306
requires that behavior alongside the default Go mode.

## Decision

Extend the existing quality runner with a required .NET phase. Fetch revision
`6a5706283022e865f0e490e85ec7a7c5f4f891e0` into an owned temporary Git checkout,
check its HEAD, copy the existing authored fixture into a sibling temporary
directory, and build only `net8.0`. Pass the absolute assembly path only to the
tagged Go test process. Run gossip, requests and both failover directions once,
without replaying ordinary root tests. Require every named scenario to pass;
reject skipped/empty/incomplete results. Join cleanup errors into quality.
Reuse the existing evidence producer, not a new verifier recipe or artifact
format. Ordinary quality remains the sole acceptance command.

The isolated peer phase overlaps Go suites, with independently owned results
joined before smoke/profile acceptance. Its in-memory provider, dynamic loopback
ports and private source/output directories avoid the fixed service ports used
by root integration packages. Root packages remain serialized, and profiles
remain isolated from the peer phase. This avoids serial cold preparation work
without dropping acceptance or increasing timeouts.

## Consequences

Verifier hosts now need Git, public source/NuGet download access, the .NET 8 SDK
or a later SDK, and the .NET 8 runtime. Missing prerequisites fail quality;
the runner does not install an SDK, choose another revision or skip acceptance.
Root-only coverage stays separate. Source, binaries and generated outputs stay
outside the task checkout and are removed after the phase, including failures.
Manual tagged runs retain the existing default local fixture assembly path.

The production identity fix is a private pair key. Public identity formatting,
wire fields, default hashing and interoperability opt-in remain unchanged.
The [inventory](../cluster/placement-dotnet.md) records intentional differences
and recovery bounds. Revisit the pin and target explicitly when changing .NET
support; missing peer prerequisites must never pass through vectors alone.
