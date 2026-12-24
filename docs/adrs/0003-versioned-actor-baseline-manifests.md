# ADR 0003: Versioned actor workload manifests

Status: Accepted

## Context

The in-process ping and spawn-tree examples are independent Go modules using
the local library checkout. Their legacy interactive/large-workload output
does not identify a reproducible measurement or provide shared evidence for
future profiling and instrumentation. Tooling traces cannot substitute for
executing these library workloads.

## Decision

Add opt-in smoke and measurement presets at the existing example entry points.
Use the standard-library runner and shared `examples/benchmark` contract,
versioned as `protoactor.workload-run.v1`, with a portable JSON Schema.
Preserve legacy invocation and keep baseline runs free of profiling/exporters.

Attest both executable build metadata and the actual local library replacement
against a clean Git checkout, checked before and after each run. Include
resolved parameters, environment, independent work accounting, UTC intervals
and separate warm-up/setup/teardown. Exact work and joined ownership decide
success; machine speed does not. Reject unsafe inputs before allocation.

The shared package lives outside `internal` because the independent example
modules have top-level module paths and cannot import the library's internal
packages. Their existing module identities and replacement directives stay intact.

Canonical quality owns twice-per-workload smoke execution, prints the commands
and sanitized manifests, and retains generated receipts outside tracked source.
Ordinary module tests retain stronger deterministic behavior and failure proofs.
Because Go VCS discovery does not recognize linked-worktree `.git` files on
the installed toolchain, quality runs the smokes in a disposable normal clone
of the exact clean candidate commit, checks the manifest revision against that
candidate, and joins clone cleanup on success and failure. Missing executable
VCS metadata remains an error; runtime HEAD is never substituted for it.

## Consequences

Both modules share one manifest and accounting model without a dependency or
new verifier recipe. Future modes may reuse the contract while retaining their
own collection owners. Comparisons still require matched hardware/toolchains.
The clean-checkout/VCS requirement deliberately rejects ad-hoc dirty-source or
unstamped executable measurements. CPU model availability is explicit.

Resource limits are conservative example-runner policy, not core actor limits.
Revisit ceilings with an explicit larger-workload requirement; version the
manifest when changing field meanings or timing/accounting boundaries. Profiles,
OTel exporters and Faktorial configuration remain separate work.
