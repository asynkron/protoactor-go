---
title: "Remote message decoding could be separated from delivery and security checks"
summary: "A helper could validate and decode one envelope at a time while handleMessageBatch keeps control of delivery and security checks. The existing error policy would still apply. The reader logs decoding or root conversion errors and skips that envelope, while a malformed reference stops the batch."
component: "Remote message delivery"
---

# Remote message decoding could be separated from delivery and security checks

Status: extraction proposed for evaluation; codec-error isolation and transport authentication already accepted in ADRs 0008 and 0012.
Owner: `remote`, specifically `endpointReader.handleMessageBatch`, with stream admission in `endpointReader.Receive`.
Task: fk180, Architecture Proposals, 2026-12-24.
Refresh: fk516, Architecture Proposals, 2026-12-28; documentation only.
Refresh: fk806, Architecture Proposals, 2027-01-01; documentation only.

## Evidence and scope

The original proposal inspected `2fe82c34692d4054361f737c3df968e748e394c7`.
The fk516 refresh rechecked source at
`1876e903330b8fd49ac00cea5f7463485cc2410f`; the proposal had not changed since
fk180, but its codec-error-stop guidance had been superseded by accepted
[ADR 0008: isolate remote envelope codec errors](../../../adrs/0008-remote-envelope-codec-errors.md).
[The batch reader at the refresh revision](https://github.com/asynkron/protoactor-go/blob/1876e903330b8fd49ac00cea5f7463485cc2410f/remote/endpoint_reader.go#L183-L302)
combines per-envelope reference validation, sender/target reconstruction,
deserialization metrics, payload decoding, root conversion and delivery/security
policy in one method. The concern is the review burden of changing decoding
while keeping delivery policy intact; this is not evidence of a current defect.

The fk806 refresh rechecked the owning source at
`1403cc3be190255334eb9f52784b782ccd450471`.
[Receive at that revision](https://github.com/asynkron/protoactor-go/blob/1403cc3be190255334eb9f52784b782ccd450471/remote/endpoint_reader.go#L71-L156)
calls `authenticate(stream.Context())` before constructing/registering a reader
stream or calling `Recv` for a caller-controlled handshake or payload.
[ADR 0012: authenticate cluster remoting before dispatch](../../../adrs/0012-authenticated-cluster-remoting.md)
accepts this admission boundary separately from logical sender PIDs and member
declarations. The [batch reader at the same revision](https://github.com/asynkron/protoactor-go/blob/1403cc3be190255334eb9f52784b782ccd450471/remote/endpoint_reader.go#L183-L302)
retains ADR 0008's codec/root-conversion continuation and fatal malformed-reference
behavior. The missing constraint in this proposal is transport admission, not a
runtime authentication defect.

The original Investigation's Project Health remote/files observation,
generated `2026-12-24T05:16:24.967447297Z`, reports file maximum complexity 44,
cyclomatic complexity 41 and nesting 5 for `endpoint_reader.go`. Results are
partial, with Go 1.25/1.26 and `examples/Makefile` parser warnings. These are
file-level prioritization signals, not independently measured method scores or
proof of a performance benefit. Investigation's live gopls overview confirmed
the method range; Build's overview refresh timed out and supplies no new
semantic confirmation. Those are historical observations. The fk516 selection
signal is Project Health remote/files generated `2026-12-28T01:00:49.889518196Z`
at `af0fc722c1d3e10aa1d3879d9a77142ebbd3ede8`: complexity 44, cyclomatic 41,
nesting 5, explicitly stale and partial, with Go-version and `examples/Makefile`
parser warnings. It is not a fresh measurement at the refresh revision.
Investigation's live gopls lookup confirmed `handleMessageBatch` at lines
183–302 there; Build's direct source reads confirm returned codec and
root-conversion errors log and continue, while malformed references return an
error. This correction preserves that accepted behavior; it does not accept
the optional extraction or claim a performance improvement.

The original bounded proposal inventory contained the
[Kubernetes mapping proposal](kubernetes-pod-member-mapping.md) and
[OpenTracing span-ownership proposal](opentracing-receive-span-ownership.md).
Neither owns this boundary. ADRs 0001 (persistence/passivation) and 0002
(extension finalization) concern different lifetimes. The existing
[remote lookup rule](../../../rules/remote-batch-lookups.md) owns index safety;
fk162 records the malformed-reference repair already delivered by fk93.
The [fk53 transport audit](../../../compliance/remote-performance-audit.md)
supplies historical codec/transport and compliance context, not approval of a
new extraction. The original Investigation's open-work review identified fk175-fk178 as
benchmark/telemetry work and gh1250/gh1144 as other concerns; this proposal does
not repeat their work. That retained inventory is bounded context, not a claim
that all current or future related tasks have been excluded.

For fk516, Investigation's bounded inventory found this existing proposal owns
the boundary and ADR 0008 supersedes its error semantics. fk180 and fk303 are
closed/done; its remote open-task query found zero results on 2026-12-28. These
bounded task observations do not make the older inventory current or authorize
new runtime work.

For fk806, Investigation inventoried nine architecture proposal filenames and
ADRs 0001–0013. This proposal still owns the extraction; the watcher proposal
references ADR 0012 for a separate boundary. Owning fk516 is closed/done, and
the bounded open remote-task query returned zero. Project Health remote/files
generated `2027-01-01T14:11:51.975256137Z` at the fk806 revision reports maximum
complexity 44, cyclomatic 41 and nesting 5, with partial-state, Go-version and
`examples/Makefile` parser warnings. It selects a review concern, not proof of
a defect or improvement. Published CodeGraph resolves `Receive` and
`handleMessageBatch` there, but caller coverage is partial. Markdown discovery
and live gopls overview timed out; neither supplies successful empty evidence.
These are retained Investigation observations, not fresh execution in Build.

## Proposed boundary and alternative

Keep transport authentication in `Receive`, before reading the handshake or any
payload, outside any per-envelope decoding helper. Preserve the subsequent
handshake and blocklist admission checks there. Cluster construction requires
authentication, including clients; standalone remoting's trusted-network mode
remains distinct, as ADR 0012 records. Sender-address restoration and explicit
forwarding addresses are reply-routing data. Neither sender PIDs nor handshake
member declarations establish authentication or bind an individual member
identity; the shared credential grants full cluster messaging authority.

Evaluate the smallest package-private separation of one envelope's validation,
PID reconstruction, decoding and root conversion from delivery policy. Keep the
batch loop and dispatch/security branches together in `handleMessageBatch`.
Validate/decode one envelope, dispatch it if decoding succeeds and policy allows,
then advance; do not prepare a decoded batch
or introduce whole-batch prevalidation. Keep batch-wide nil/size checks before
the loop. Use existing types and ordinary Go functions; helper signature and
any internal result shape remain undecided until a concrete diff demonstrates
clearer ownership. Preserve the existing metric/log ordering explicitly rather
than assuming decoding is side-effect-free. Any helper/error boundary must let
the batch loop distinguish fatal malformed references from returned codec or
root-conversion failures that are logged and skipped. A skipped envelope must
not be dispatched or conceal a later invalid reference. Keep logging with
message type, serializer ID and target, omitting payload and header contents.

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
| Transport admission | `Receive` checks authentication before constructing/registering the reader stream or reading any handshake/payload. Authenticated mode requires exactly one valid credential value; missing, wrong or ambiguous credentials are rejected. Keep this outside per-envelope decoding. Mandatory cluster authentication and standalone trusted-network remoting remain distinct. |
| Batch admission | Nil batches fail; configured envelope limits reject the batch before delivery. Stream handshake and blocklist checks remain owned by `Receive`, after transport admission. Member declarations remain membership data, not authenticated individual identities. |
| Sequential processing | Validate/decode/dispatch each envelope in order. Returned codec or root-conversion errors are logged and skip only that envelope; valid subsequent envelopes continue. Policy rejection also skips that message and continues. A malformed reference returns an error and stops the batch/stream, including after a skipped codec failure. Earlier deliveries are not rolled back. No atomic-batch guarantee exists. |
| Wire references | Reject nil envelopes, negative/out-of-range target/type indexes and invalid/nil referenced senders before indexing or decoding that envelope. Targets/types are zero-based; sender zero means absent, positive sender indexes are one-based. |
| Identity and metadata | Restore an omitted sender address from the peer, preserve explicit forwarding addresses and per-envelope sender/target request IDs, and never mutate shared sender entries. Preserve headers and ordered delivery to the same target. Sender PID/address restoration is logical routing, not authentication. |
| Decode and observability | Use the selected serializer/type. The deserialization count increments before `Deserialize`; root-level `RootSerialized.Deserialize` follows successful payload decoding and can fail independently. Log returned errors with type, serializer ID and target, then skip the failed envelope without returning its codec error from the batch reader. Omit payload/header contents from logs. Preserve this ordering, without applying root conversion to nested messages or recovering arbitrary serializer panics. The exported serializer error contract is unchanged. |
| Remote control | Route valid `Terminated` through endpoint-manager termination handling with the same peer; ignore nil termination payload/Who. Allow Watch/Unwatch/Stop through the local process registry with current watcher validation and protected-infrastructure Stop filtering. Reject other system/mailbox messages as local-only. |
| Ordinary delivery | Preserve protected-infrastructure PoisonPill filtering and ClusterTopology filtering for local eventstream targets. Keep direct forwarding when sender/header are absent; otherwise forward the same message, sender and header in a local envelope. |

This is an untrusted wire boundary. A shorter method cannot justify weakening
access control or changing which error or delivery is observed first.
Skipping a failed envelope adds no retry, sender acknowledgement or reliable
delivery protocol, as ADR 0008 records.

## Evaluation that can support or reject extraction

Reuse the synchronous receiving-process boundary in
[endpoint_reader_batch_test.go](../../../../remote/endpoint_reader_batch_test.go).
`TestEndpointReaderRejectsInvalidBatchReferences` independently checks controlled
errors and absence of malformed-envelope delivery;
`TestEndpointReaderDeliversBatchMetadata` uses the synchronous
`receiveAuthenticatedBatches` harness in
[authentication_test.go](../../../../remote/authentication_test.go) to exercise
production `Receive`, including authentication and handshake before dispatch.
It checks literal ordered payloads, target/sender request IDs, headers, sender
absence and sender-table immutability through that admitted path.
`TestEndpointReaderRestoresDotNetSenderAddress` covers peer-address restoration
and explicit forwarding addresses.
`TestEndpointReaderContinuesAfterCodecFailure` observes literal before/after
deliveries and the preserved subsequent header for invalid protobuf, unknown
type, invalid JSON, invalid serializer and failed root conversion. It owns
batch continuation at the receiving-process boundary; serializer tests retain
the separate codec contract. Reuse [access-control coverage](../../../../remote/access_control_test.go)
for handshake/blocklist, protected actors and batch limits. These are existing
coverage owners, not passing results from this delivery.

Reuse `TestClusterRemotingAdmissionProtectsStateAndDelivery` in
[cluster/authentication_test.go](../../../../cluster/authentication_test.go) at
real gRPC ingress. Missing/wrong credentials with senderless or forged
member/local sender PIDs, and ambiguous credentials, must be rejected without
gossip-state injection, blocklist changes, subscription changes or delivery.
The authorized senderless case must retain gossip-state and subscription
changes, the intended blocklist effect and topic/direct payload delivery.
Together with authenticated metadata coverage, these observations distinguish
transport authority from routing identity. Reuse these independent owners;
do not add helper assertions or duplicate security tests for this correction.

For a future implementation, first inspect those cases for material gaps.
The remaining malformed-reference gap is valid-prefix delivery followed by a
later invalid reference. If still missing, extend the same receiving-process
recorder with literal valid-first, invalid-reference-second, valid-third inputs.
Observe the first delivery, the returned error and absence of second/third
delivery synchronously after the reader returns. Also establish that a skipped
codec failure cannot mask a later invalid reference. Reuse the existing codec
and root-conversion continuation case; do not add duplicate coverage or expect
those failures to stop later valid delivery. Avoid
sleeps, private helper call counts, source-shape assertions or a second copy of
codec/security tests. This is future evaluation guidance, not new test code.

Support extraction only if independent boundary observations preserve the
table above and a reviewer can locate decoding and delivery policy more
directly in the concrete diff. Reject or revise it for changed prefix/error
behavior (including codec continuation and fatal malformed references),
weakened or delayed transport admission, changed authorized state/delivery,
PID/header identity, metric timing, root conversion, security filtering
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
