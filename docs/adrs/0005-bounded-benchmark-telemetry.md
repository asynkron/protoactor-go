# ADR 0005: Bounded benchmark telemetry and collector attribution

Status: Accepted

## Context

Project-wide tooling telemetry cannot establish the behavior of the ping and
spawn benchmarks. These independent example modules already share a clean-source
manifest, exact work accounting and native quality evidence owner (ADR 0003).
The actor OTel middleware uses global provider/propagation hooks and records
actor identifiers that should not enter downstream benchmark evidence.

## Decision

Add an explicit instrumented mode around the existing runner. Generate the
manifest run ID once, before collection. Use distinct benchmark service names,
the measured revision and a deterministic configuration hash in SDK resource
attributes and in both sanitized signals. Baseline and legacy paths install no
provider, exporter or middleware. Instrumented runs reject profiling flags.

Use the existing actor receiver/sender middleware only for a bounded prefix of
measured workload receives; propagate incoming context on subsequent unsampled
sends. Exclude warm-up, lifecycle and response-collector traffic. Descendant
tree props share the run budget. Give each measured iteration its own trace root
so tooling parents cannot enter the benchmark trace. Capture one structured log
inside each selected active receive span, after the actor returns. SDK spans end
synchronously into a local sink, projected onto explicit allowed fields.

Reuse the installed OTel SDK and standard-library HTTP client. After all actor
work joins, flush and shut down the SDK and optionally POST one bounded JSON
summary to an explicitly configured sink. This versioned transport is **not
OTLP**. It needs no collector credentials or new dependencies. Avoid hidden
environment configuration, proxy discovery, redirects, retries and response-body
logging. The manifest reports disabled, success or failure; the posted snapshot
reports pending because a request cannot attest its own acknowledgement.

Select downstream records by the entire identity before validating trace/log
joins and iteration ancestry. Reject incomplete selected evidence. Retain the
same UTC window, sampling accounting and export outcome with both signals.
Canonical quality exercises both CLIs, with export off and a local HTTP sink,
and retains sanitized correlation and mixed-service/run exclusion evidence.

## Consequences

This is representative telemetry, not a census or a performance comparison.
The first-N policy can favor early actors; concurrent selection order varies.
At most 256 receives/logs and 100 iteration roots are retained; HTTP serialization
is capped at 1 MiB. Cleanup/export gets a separate five-second budget, even after
workload cancellation. HTTP success attests acknowledgement, not durable storage.

Instrumented runs temporarily own the global SDK hooks, serialize with each
other, restore prior hooks on return and require no unrelated instrumented actor
systems in the process. This limitation belongs to the standalone examples;
core actor semantics remain unchanged. Revisit the transport with an explicit
OTLP interoperability requirement, larger evidence contract, or concurrent
embedding requirement. Instrumented timings stay separate from baseline/pprof.
