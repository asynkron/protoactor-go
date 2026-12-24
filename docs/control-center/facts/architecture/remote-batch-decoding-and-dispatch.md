# Proposal: separate remote envelope decoding from delivery policy

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `remote`, specifically `endpointReader.handleMessageBatch`.
Task: fk180, Architecture Proposals, 2026-12-24.

## Evidence and scope

Build rechecked source at `2fe82c34692d4054361f737c3df968e748e394c7`, the
same HEAD used by Investigation. No later checkout change superseded its
finding. [The batch reader](../../../../remote/endpoint_reader.go#L179)
combines per-envelope reference validation, sender/target reconstruction,
deserialization metrics, payload decoding, root conversion and delivery/security
policy in one method. The concern is the review burden of changing decoding
while keeping delivery policy intact; this is not evidence of a current defect.

Investigation's Project Health remote/files observation at that revision,
generated `2026-12-24T05:16:24.967447297Z`, reports file maximum complexity 44,
cyclomatic complexity 41 and nesting 5 for `endpoint_reader.go`. Results are
partial, with Go 1.25/1.26 and `examples/Makefile` parser warnings. These are
file-level prioritization signals, not independently measured method scores or
proof of a performance benefit. Investigation's live gopls overview confirmed
the method range; Build's overview refresh timed out and supplies no new
semantic confirmation. The source observations here come from direct file reads.

The bounded proposal inventory contains the
[Kubernetes mapping proposal](kubernetes-pod-member-mapping.md) and
[OpenTracing span-ownership proposal](opentracing-receive-span-ownership.md).
Neither owns this boundary. ADRs 0001 (persistence/passivation) and 0002
(extension finalization) concern different lifetimes. The existing
[remote lookup rule](../../../rules/remote-batch-lookups.md) owns index safety;
fk162 records the malformed-reference repair already delivered by fk93.
The [fk53 transport audit](../../../compliance/remote-performance-audit.md)
supplies historical codec/transport and compliance context, not approval of a
new extraction. Investigation's open-work review identified fk175-fk178 as
benchmark/telemetry work and gh1250/gh1144 as other concerns; this proposal does
not repeat their work. That retained inventory is bounded context, not a claim
that all current or future related tasks have been excluded.

## Proposed boundary and alternative

Evaluate the smallest package-private separation of one envelope's validation,
PID reconstruction, decoding and root conversion from delivery policy. Keep the
batch loop and dispatch/security branches together in `handleMessageBatch`.
Decode one envelope, dispatch it, then advance; do not prepare a decoded batch
or introduce whole-batch prevalidation. Keep batch-wide nil/size checks before
the loop. Use existing types and ordinary Go functions; helper signature and
any internal result shape remain undecided until a concrete diff demonstrates
clearer ownership. Preserve the existing metric/log ordering explicitly rather
than assuming decoding is side-effect-free.

Retaining the current implementation is a valid alternative. All ordering and
policy are visible locally, and indirection could make this security-sensitive
path harder to review. Reject extraction if it only moves nesting, needs a new
interface/framework, duplicates validation, obscures early exits or distributes
security decisions across helpers. Public API/wire changes, new dependencies,
telemetry and benchmarks are outside this proposal. No runtime patch or new
ADR is authorized by this evaluation document.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Batch admission | Nil batches fail; configured envelope limits reject the batch before delivery. Stream handshake and blocklist checks remain owned by `Receive`. |
| Sequential processing | Validate/decode/dispatch each envelope in order. A later invalid reference, decoding error or root-conversion error returns after any earlier deliveries; those deliveries are not rolled back. Policy rejection skips that message and continues. No atomic-batch guarantee exists. |
| Wire references | Reject nil envelopes, negative/out-of-range target/type indexes and invalid/nil referenced senders before indexing or decoding that envelope. Targets/types are zero-based; sender zero means absent, positive sender indexes are one-based. |
| Identity and metadata | Restore an omitted sender address from the peer, preserve explicit forwarding addresses and per-envelope sender/target request IDs, and never mutate shared sender entries. Preserve headers and ordered delivery to the same target. |
| Decode and observability | Use the selected serializer/type and propagate its error. The deserialization count increments before `Deserialize`; root-level `RootSerialized.Deserialize` follows payload decoding and can fail independently. Preserve error logging and this ordering, without applying root conversion to nested messages. |
| Remote control | Route valid `Terminated` through endpoint-manager termination handling with the same peer; ignore nil termination payload/Who. Allow Watch/Unwatch/Stop through the local process registry with current watcher validation and protected-infrastructure Stop filtering. Reject other system/mailbox messages as local-only. |
| Ordinary delivery | Preserve protected-infrastructure PoisonPill filtering and ClusterTopology filtering for local eventstream targets. Keep direct forwarding when sender/header are absent; otherwise forward the same message, sender and header in a local envelope. |

This is an untrusted wire boundary. A shorter method cannot justify weakening
access control or changing which error or delivery is observed first.

## Evaluation that can support or reject extraction

Reuse the synchronous receiving-process boundary in
[endpoint_reader_batch_test.go](../../../../remote/endpoint_reader_batch_test.go).
`TestEndpointReaderRejectsInvalidBatchReferences` independently checks controlled
errors and absence of malformed-envelope delivery;
`TestEndpointReaderDeliversBatchMetadata` checks literal ordered payloads,
target/sender request IDs, headers, sender absence and sender-table immutability.
`TestEndpointReaderRestoresDotNetSenderAddress` covers peer-address restoration
and explicit forwarding addresses. Keep codec behavior owned by serializer
tests and reuse [access-control coverage](../../../../remote/access_control_test.go)
for handshake/blocklist, protected actors and batch limits. These are existing
coverage owners, not passing results from this delivery.

For a future implementation, first inspect those cases for material gaps.
In particular, the batch cases above do not establish valid-prefix delivery
followed by a later error. Extend the same receiving-process recorder with
literal valid-first, failing-second, valid-third inputs, separately for an
invalid reference and an undecodable payload. Observe the first delivery, the
returned error and absence of second/third delivery synchronously after the
reader returns. Assess root-conversion failure and skipped-policy-message
continuation at their actual owning boundaries before adding cases. Avoid
sleeps, private helper call counts, source-shape assertions or a second copy of
codec/security tests. This is future evaluation guidance, not new test code.

Support extraction only if independent boundary observations preserve the
table above and a reviewer can locate decoding and delivery policy more
directly in the concrete diff. Reject or revise it for changed prefix/error
behavior, PID/header identity, metric timing, root conversion, security filtering
or more fragmented ownership. Passing tests alone does not establish improved
readability; a lower complexity score alone does not establish correctness or
speed. No runtime or performance experiment has been executed for this proposal.

## Delivery and remaining decision

This delivery changes documentation only. Existing lookup guidance covers the
prevention rule; no duplicate rule, component diagram, architecture dependency
update or ADR is required because no component relationship or decision changes.
Accepting and implementing an extraction remains separate work.

No Faktorial Runtime Notes section was supplied. No lint, tests, typechecks,
builds or acceptance commands ran in Build. Ordinary native `run-quality`
targeting review uses the Windows `make.cmd` quality owner; repository lint/test
requirements and Consul preparation where applicable belong to that verifier.
Its result is pending. This document does not certify performance or extend the
historical audit's compliance assurances.
