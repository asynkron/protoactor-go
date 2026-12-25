# Proposal: evaluate quality collector package-completion ownership

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `internal/quality`, specifically `(*results).collect`.
Task: fk285, Architecture Proposals, 2026-12-25.

## Evidence and scope

Build rechecked owning source at `a06668235e2aff2ad0b4621ba4bf7f74f9f51d1c`,
the same revision used by Investigation. Live gopls `find_symbol` returned
`state=ok`, one untruncated result for `collect` at lines 211-294, with document
fingerprint `sha256:9bc8fe34e97ffb5d3ac7abb90618508d10617a66b61eb842937e33af407fe7ff`.
Direct source reads confirm that
[collect at the inspected revision](https://github.com/asynkron/protoactor-go/blob/a06668235e2aff2ad0b4621ba4bf7f74f9f51d1c/internal/quality/main.go#L211-L295) combines JSON decoding,
package/test lifecycle validation, bounded diagnostics and aggregation.
Package-terminal validation, active-test diagnostic flushing and package removal
are nested within the shared test/package pass/fail/skip branch. The concern is
the review burden of maintaining those responsibilities together. No current
runtime defect, speedup or allocation benefit is established.

The closed evidence-only Project Health review fk281 at
`ef07145a9ea39b2008a4d6cb7869dc62f1f23023` nominated this concern and acknowledged
the earlier fk271 report. Its collector fingerprint matches the current source.
Those reviews are evidence, not approval of runtime extraction or outstanding
implementation dependencies. Their partial file-level Health measurements are
historical prioritization signals, not fresh or method-specific measurements.
The retained warnings concern processing Go 1.26 source with a Go 1.25 processor
and an `examples/Makefile` parser failure; unmeasured code remains unknown.

Build checked the four existing architecture proposals:
[Kubernetes mapping](kubernetes-pod-member-mapping.md),
[OpenTracing span ownership](opentracing-receive-span-ownership.md),
[remote decoding/dispatch](remote-batch-decoding-and-dispatch.md) and
[cluster lookup/retry ownership](cluster-request-lookup-retry-ownership.md).
None owns quality collector completion. ADRs 0001-0007 concern persistence and
passivation, extension finalization, benchmark manifests, profiles, telemetry,
linked captures and fact staging; benchmark collectors are a different boundary.
The current complete open task inventory has four records: fk285, fk260
(OTel facts), gh1250 (request headers) and gh1144 (project activity). Together
with Investigation's bounded closed-task check finding fk281/fk271, this reveals
no separate collector delivery owner. This is a dated bounded check, not a
claim about all future work. No later checkout change superseded the concern.

## Proposed direction and alternative

Evaluate the smallest package-private package-run completion boundary that
keeps terminal validation, failure-diagnostic flushing and cleanup together.
Prefer ordinary Go functions and existing types. The helper signature and any
internal state shape remain undecided until a concrete diff demonstrates
clearer ownership; this proposal does not authorize an extraction.

Keep stream decoding, event admission and invocation-wide completeness visible
in `collect`. Keep count/identity/observation aggregation in
[record](../../../../internal/quality/main.go#L297), process execution and exit
classification in [runGoTest](../../../../internal/quality/main.go#L180), and
evidence status/publication in
[writeEvidence](../../../../internal/quality/main.go#L315). Package cleanup must
not acquire authority to publish complete evidence or reinterpret process exits.

Retaining the current explicit branches is a valid alternative. They keep event
ordering local, and a helper could fragment that ordering or obscure rejection
and diagnostic ownership. Reject separation that only moves nesting, duplicates
state, needs a new interface/framework or makes cleanup harder to follow.
Line count alone does not establish improved reviewability.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Package versus test | Package terminal events delimit streams and never count as tests. Only terminal test events contribute counts, identities, failure lists and duration observations. A package failure without matching failed-test evidence is incomplete. |
| Invocation completeness | Every `collect` invocation must independently produce tests. Earlier module counts cannot make a later empty or package-only stream acceptable. Reject unfinished packages or active tests, malformed JSON, build failures and invalid lifecycle events. |
| Interleaving | Track running tests and failure state per package. Identically named tests in different packages and subtest identities remain distinct; one package cannot validate or consume another's events or diagnostics. |
| Terminal validation | A package must exist before its terminal event; a test must be active before its terminal event. On package termination, active tests or disagreement between package failure and observed test failure mark results incomplete. Removing package state must not erase that error. |
| Failure diagnostics | Before rejecting an abrupt package failure, flush retained package output and active-test diagnostics. Retain ordinary failed-test diagnostics before later successful output can displace them. Useful panic diagnostics never make incomplete evidence complete. |
| Retention | Preserve trailing diagnostic bytes, current 16 KiB per-test and 64 KiB per-package limits, and omitted-byte accounting. Do not impose deterministic map iteration or active-test log ordering. |
| Process outcome | Keep `runGoTest`'s per-invocation failure delta and process-exit handling. Only a normal exit code 1 with observed test failures can supply comparable failure evidence; collector errors and other command failures remain errors. |
| Publication | Preserve public evidence schema and status meanings. `writeEvidence` publishes `complete` with a payload only without a problem, otherwise `translation_failed` with a reason. Lint/service prerequisites and cleanup errors remain relevant even when some tests were collected. |

## Evaluation that can support or reject separation

Reuse the existing deterministic owner-boundary cases in
[main_test.go](../../../../internal/quality/main_test.go):

- `TestInterleavedPackages` checks independent literal counts, failed identity
  and duration observation across interleaved packages and a skipped subtest.
- `TestIncompleteResultsCannotMatchBaseline` rejects empty, truncated, garbled,
  build-failed, package-only and invalid lifecycle streams despite earlier
  genuine failed-test evidence.
- `TestLaterModuleCannotHideEmptyResults` protects per-invocation completeness.
- `TestFailureDiagnosticsSurviveLaterSuccessfulOutput` and
  `TestFailureDiagnosticsReportTruncation` protect failure retention and bounded
  diagnostic tails with omission accounting.
- `TestAbruptPackageFailureRetainsActiveTestDiagnostics` requires both package
  and active-test diagnostics while rejecting the incomplete stream.
- `TestPrerequisiteFailureCannotPublishCompleteEvidence` protects publication
  status and absence of an acceptance payload when a prerequisite fails.

These cases supply literal event streams or an explicit publication error and
inspect independently expected results, errors and diagnostics. Reuse them;
do not add helper-shape assertions, private call counts, timing thresholds or
duplicate tests for a documentation evaluation. They do not prove every possible
event sequence or establish a performance benefit. No tests were run in Build.

Support a future separation only if a concrete diff makes package completion
and cleanup easier to review while preserving the table's outcomes and existing
coverage. Reject it if acceptance completeness, identities, diagnostic retention
or process/publication policy changes, useful coverage must be weakened, or
indirection outweighs clarity. Passing tests alone cannot establish readability.
Any material uncovered behavior should be assessed at the collector or
publication owner before adding coverage, rather than testing a private helper.

## Delivery and remaining decision

This delivery adds only this proposal. It changes no runtime, API, schema,
dependency, test, quality policy or native verifier ownership. No proof script,
new prevention rule, ADR reservation or architecture-model update is needed:
there is no accepted implementation decision or changed component relationship.
No additional compliance context or Faktorial Runtime Notes section was supplied
for this task. Existing evidence acceptance semantics remain the constraint.

The reviewer can trace the concern to revision-linked owning source, distinguish
the maintainability observation from the extraction hypothesis and decide what
would support or reject a future candidate. Acceptance of this document does
not approve runtime extraction. Ordinary native `run-quality` targeting review
owns lint and all repository tests through Windows `make.cmd quality`, including
Consul preparation where applicable. No local lint, test, typecheck, quality or
benchmark result is claimed; native acceptance remains pending.
