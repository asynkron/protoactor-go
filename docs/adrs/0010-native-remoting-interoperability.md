# 0010: Run pinned direct Go / .NET remoting in canonical quality

Status: Accepted

## Context

The Go/.NET remoting contract requires real request/reply in both directions.
Go-only batch fixtures can protect decoding but cannot establish that the
other runtime responds. Existing dotnet-tagged cluster fixtures exercise
activation and placement and are not selected by ordinary root-module tests.
Faktorial task agents hand tests and builds to the native quality owner.

## Decision

Add direct transport acceptance to the existing repository quality runner.
Reuse the gossip-dotnet executable with a separate remoting-only mode and
select only remote.TestDotNetRemoting. Keep the existing cluster modes intact.
Fetch Proto.Actor .NET commit
`6a5706283022e865f0e490e85ec7a7c5f4f891e0` into an invocation-owned temporary
checkout and build a temporary copy of the fixture against its net8.0 target.
The canonical build sets `RemotingOnly=true`, selecting only the Proto.Remote
project reference and direct entry point. Standalone cluster fixture builds keep
their existing Proto.Cluster reference and modes.
Use the Go candidate selected by canonical quality. Never substitute a moving
.NET branch, a sibling worktree or a previously built fixture.

Require exactly one passing live case in native test evidence. Missing SDK,
runtime, fetch/build access, skipped execution and cleanup errors fail the
gate. Preserve ordinary lint, Consul-backed full tests and Go-only reader/writer
coverage. No additional Faktorial recipe or agent-session quality run is used.

Run the independent direct-remoting phase alongside the Go suites inside the
same quality process. It owns allocated loopback ports, temporary source/build
outputs and a private result report. Join it before baseline/profile work and
merge its observations only after completion, preserving one writer per report.
Errors and cleanup failures still fail the gate. This overlaps prerequisite
work without skipping checks.

The repository command watchdog is 30 minutes for the complete quality gate.
The former 15-minute budget repeatedly expired before profile acceptance could
finish after lint, suites and peer setup. Keep individual test/workload timeouts
and required evidence unchanged; the overall budget must allow all required
phases to finish, rather than silently accepting a canceled partial run.

## Consequences

Full quality now requires Git, a net8.0-capable SDK, the .NET 8/ASP.NET Core
runtime and GitHub/NuGet access. Fetching and building the pinned peer adds
setup cost and an explicit network prerequisite. Temporary source and build
outputs are removed after the phase, including failure paths. This avoids
depending on untracked build artifacts or adding cluster activation to the
transport contract. The ordinary standalone Go tests remain runnable without
.NET; they alone do not satisfy cross-runtime acceptance.

Wire fields, server handshake rules and production routing remain unchanged.
The per-behavior assessment, intentional encoding difference and unsupported
client-mode mapping are in [remoting-dotnet.md](../remoting-dotnet.md).

## Verification

The native phase checks zero/nonzero Go request IDs at the reply destination,
concurrent .NET future completion, and senderless deliveries with and without
headers in both directions. The in-memory batch regression covers compressed
and explicit forwarded sender addresses without shared-table mutation.
Runner tests reject skipped, absent, failed, duplicate and foreign test results.
Execution belongs to canonical native quality; this ADR records no passing run.

Reservation: task `fk304`, key `fk304-native-direct-remoting-acceptance`,
allocated `2026-12-25T13:14:25.128354557Z` by the native ADR owner.
