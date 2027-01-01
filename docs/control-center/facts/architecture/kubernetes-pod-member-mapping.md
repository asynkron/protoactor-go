---
title: "Kubernetes pod validation could be separated from cluster member selection"
summary: "A helper could check each pod’s readiness and decode its member labels, leaving mapPodsToMembers to sort pods and resolve duplicate member IDs. The earliest fully valid pod would still win, so an earlier pod with an invalid port could never block a valid one."
component: "Kubernetes discovery"
---

# Kubernetes pod validation could be separated from cluster member selection

Status: proposed for evaluation; no accepted architecture decision.
Owner: `cluster/clusterproviders/k8s`, specifically `mapPodsToMembers`.
Task: fk145, Architecture Proposals, 2026-12-23. Finding source: closed fk139.

## Evidence and scope

Investigation inspected source at
`fd022e45e73b2fb5652b0363ab89e1523f5ac520`. Build rechecked
`ec6d9227cfbb381dee7293fff832d37781af308d` with live gopls (`state=ok`):

- [mapPodsToMembers](../../../../cluster/clusterproviders/k8s/k8s_provider.go#L550)
  occupies lines 550-641 at the Build revision. Its body is unchanged from
  Investigation's lines 545-636. Later provider changes concern watch shutdown.
- [TestMapPodsToMembers_ValidationAndDuplicateMemberID](../../../../cluster/clusterproviders/k8s/k8s_provider_unit_test.go#L266)
  remains the owning output test. Other tests changed after Investigation;
  this mapping case still asserts concrete member ID, host, port and kinds.

The Investigation's refreshed Project Health observation describes published
revision `ec6d9227cfbb381dee7293fff832d37781af308d`, generated
`2026-12-23T21:04:30.96454666Z`: provider-file maximum complexity 28,
cyclomatic complexity 25 and nesting 4. Measurements were partial, with
Go 1.25/1.26 version warnings and `examples/Makefile` parser warnings. These
file-level numbers are an inspection lead, not a function-specific score or
evidence of a defect, slowdown or benefit from extraction. fk139's earlier
Health observation had its own revision and timestamp; it is not the refreshed
measurement above. Neither observation is an executed runtime comparison.

The bounded duplicate review found only the existing OpenTracing proposal in
the architecture proposal directory. ADRs 0001 (persistence/passivation) and
0002 (actor extension finalization) do not own this mapping concern. The
[cluster resource lifecycle rule](../../../rules/cluster-resource-lifecycles.md)
covers watches and cleanup, rather than mapping policy. Investigation reviewed
the then-open work; Build's refreshed open-task list contains fk145, fk146
(OpenTelemetry mapping), gh1250 (RootContext headers) and gh1144 (project
updates). None of the other listed tasks owns this concern. fk139 is closed
evidence, not a completion dependency. This check is bounded to that inventory
and those documents, not a claim that no related work can exist.

## Observed responsibility boundary

One routine currently collects non-nil pods, sorts by creation timestamp then
UID, filters eligibility, decodes member labels, arbitrates duplicate IDs and
constructs the ordered member list. Changing readiness or a label requires
reviewing collection policy in the same routine. This responsibility overlap
is a maintainability concern; no incorrect membership is established.

Evaluate a small package-private per-pod validation/decoding helper returning
a valid member candidate or exclusion. Keep deterministic collection ordering,
the seen-ID map, winner selection and output append together in
`mapPodsToMembers`. Reserve an ID only after the candidate passes all checks.
Use ordinary Go functions and existing types; choose a signature only after a
concrete diff shows a clearer boundary.

Retaining the current design is a valid alternative: it keeps policy and its
ordering directly visible, avoids indirection and already has behavior coverage.
Reject extraction if it splits validation among callbacks, introduces a new
framework or dependency, or merely moves nesting without making ownership
clearer. A public API change or watch/resource redesign is outside this proposal.

## Membership invariants

Any future candidate must preserve:

- Non-nil pods ordered by creation timestamp, then UID; accepted members retain
  that order regardless of Go map iteration order.
- Exclusion of terminating pods, non-running pods and pods with empty IPs.
  Readiness requires non-empty container statuses and every reported container
  ready; do not substitute a different Kubernetes readiness condition.
- Whitespace-trimmed, non-empty member IDs and decimal ports in 1-65535 under
  the current parsing rules. Host remains the pod IP.
- The earliest eligible, fully valid pod wins a colliding member ID across
  distinct UIDs. An earlier invalid-port pod must not reserve the ID and
  suppress a later valid pod. Preserve the existing same-UID exception.
- Only labels with the kind prefix, non-empty suffix and exact value `true`
  contribute kinds; kinds remain sorted.
- Provider public APIs, namespace selection and ownership of clients, watches
  and other resources.

Diagnostic ordering needs explicit review: today duplicate detection precedes
port parsing, while ID reservation follows successful parsing. Decoding the
whole pod before collision checks could log an invalid port for a duplicate
that currently logs only the collision. Do not silently promise identical logs;
preserve their order or explicitly assess any diagnostic change in future work.

## Evaluation that can support or reject extraction

Reuse `TestMapPodsToMembers_ValidationAndDuplicateMemberID` at the mapping
boundary. It checks literal member output for a valid pod and later duplicate,
terminating pods, absent container statuses, empty IDs/IPs, invalid ports and
kind-label parsing. This independent output contract is useful; no private
helper-shape or call-count assertions are needed.

For a future implementation, inspect and strengthen this owning coverage only
for material gaps: multiple accepted members with timestamp ordering and a UID
tie-break, different insertion orders for the same pod set, and an earlier
invalid-port duplicate followed by a valid candidate. Compare the full ordered
IDs, hosts, ports and kinds to literal expected results, rather than computing
expectations with the mapper itself. Review nil, non-running and unready input
coverage before adding cases. These are evaluation gaps, not observed failures.

Support extraction only if those deterministic observations remain intact and
a reviewer can locate per-pod decoding and collection arbitration more directly
in the concrete diff. Reject or revise it if membership/order changes, an
invalid pod claims an ID, diagnostics change without assessment, or policy
becomes more fragmented. Passing tests or a lower complexity score alone does
not establish a readability improvement.

## Delivery and remaining decision

This delivery is the proposal only. No runtime, tests, dependencies, ADR or
general prevention rule changes are needed. A future decision to extract the
helper requires its own concrete diff and evaluation.

Build did not run tests, lint, typechecks or acceptance commands. Ordinary
native `run-quality` targeting review owns repository lint/tests and required
service preparation, including Consul where applicable, using the Windows
`make.cmd` entry point. Its result is pending. The future extraction evaluation
above has not been executed; no operational or performance assurance is made.
