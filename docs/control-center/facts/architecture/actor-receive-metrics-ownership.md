---
title: "Actor receive metrics could be separated from timeout handling"
summary: "InvokeUserMessage mixes optional metrics with the logic that stops and restarts the receive timer. A private helper could record mailbox size before dispatch and duration afterward while ensuring each message is dispatched exactly once. A separate fix already ensures that wrapping a message leaves its timeout exemption intact."
component: "Actor metrics"
---

# Actor receive metrics could be separated from timeout handling

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `actor.actorContext`.
Task: fk329, Architecture Proposals, 2026-12-25.
Refresh: fk602, 2026-12-29; align timeout invariants with delivered fk487.

## Evidence and scope

The closed fk324 Project Health review nominated this maintainability concern
at source revision `bdaa0395d9ca1de5edb2690c48ea93b74dcdeb17`. Its Build Update
records source verification of `InvokeUserMessage`, not a demonstrated runtime
defect. Published complexity measurements belonged to the older revision
`30e362a5340f07d7ca9a47cfc574b08203d292ac`, generated
`2026-12-25T13:54:38.318619898Z`, with Go-version, Makefile-parser and unavailable
Git-evidence warnings. They guided inspection; they are not current measurements
or evidence that extraction improves performance.

For the original fk329 proposal, Investigation's live gopls returned complete bodies at
`a954cc15a8b8c108cdda00fcfca62a7cc10f6705`. Build rechecked the same unchanged
source revision:
[InvokeUserMessage](https://github.com/asynkron/protoactor-go/blob/a954cc15a8b8c108cdda00fcfca62a7cc10f6705/actor/actor_context.go#L551)
owns stopped-message rejection, timeout-generation filtering, timer stop/rearm,
optional metrics lookup and three branches calling `processMessage`.
[processMessage](https://github.com/asynkron/protoactor-go/blob/a954cc15a8b8c108cdda00fcfca62a7cc10f6705/actor/actor_context.go#L605)
selects receiver middleware, decorated-context receive or default receive.
The concern is that changes to optional metrics share control flow with timeout
orchestration. Maintenance cost and the benefit of extraction remain hypotheses;
no correctness or performance regression from metrics ownership is established.

The fk602 refresh rechecked the complete owning method through live gopls at
`cd8ea39302509dfe6e3bb3ffc960aaa485c7c081`:
[InvokeUserMessage](https://github.com/asynkron/protoactor-go/blob/cd8ea39302509dfe6e3bb3ffc960aaa485c7c081/actor/actor_context.go#L549)
now classifies `UnwrapEnvelopeMessage(md)` for `NotInfluenceReceiveTimeout`
and passes `md` unchanged to `processMessage` in every metrics branch.
The delivered [fk487 repair](https://github.com/asynkron/protoactor-go/commit/77b0cf0d0b8fb3d450855c882164f88be62fdff0)
fixed envelope-dependent timeout exemption; it did not extract metrics ownership.
Follow the existing [payload classification rule](../../../rules/message-envelope-classification.md):
transport wrapping must not change inactivity semantics, and classification must
not strip the envelope used for dispatch. This supersedes the original proposal's
supplied-message classification invariant.

The original fk329 bounded existing-work check found no other owner for this boundary.
Investigation refreshed 1188 Markdown documents with zero failures/errors and
returned five architecture proposals without truncation; its proposal and
`docs/adrs/` scans found no matching decision. Build's tracked-file inventory
still contains those five proposals and nine ADRs; its bounded metrics/timeout
text scan found only the cluster lookup proposal and Pub/Sub lifetime ADR, which
own different components. The
[OpenTracing receive-span proposal](opentracing-receive-span-ownership.md)
concerns tracing middleware and span lifetime, rather than optional actor metric
instruments around dispatch. Investigation's complete open-task list contained
12 tasks; Build's refreshed complete list contains 11, with no separate matching
refactor owner. These are dated, bounded checks, not a repository-wide absence
claim. fk324 is provenance, not a blocking dependency or implementation authority.

The fk602 Investigation refreshed eight architecture proposals without import
failures, errors or truncation and checked ADRs 0001–0013. fk329 owns this proposal;
fk449's closed no-change review predates fk487. fk487 is also closed and explicitly
excluded metrics refactoring. The bounded open-task query for receive metrics
returned no matches. Update this owner rather than duplicate those tasks or
create a new decision; these checks do not claim repository-wide absence.

## Proposed direction and alternative

Evaluate a small private method on `actorContext` that owns optional receive
metrics around the existing `processMessage` dispatch. Leave stopped-state and
timeout orchestration visibly in `InvokeUserMessage`. The wrapper would dispatch
once whether metrics are enabled, disabled, unavailable or missing instruments,
while retaining the current mailbox-before and duration-after observations.
Keep `processMessage` as the owner of all three dispatch paths. A new interface,
generic instrumentation framework or public API is unnecessary; the private
signature remains undecided until a concrete candidate can be reviewed.

Retaining the current explicit branches is a valid alternative: their ordering
is local and visible. Prefer it if a wrapper merely relocates nesting, hides
fallback behavior, adds state or makes timeout order harder to inspect. Fewer
lines alone do not support extraction. This proposal authorizes evaluation,
not an implementation or an accepted architectural decision.

## Behavior any future candidate must preserve

| Boundary | Current behavior to retain |
| --- | --- |
| Rejection and timeout delivery | Reject messages when stopped. Consume a valid timeout generation before translating it to `receiveTimeoutMessage` and clearing the configured timeout; ignore stale generations or ticks without extras before dispatch or instrumentation. |
| Timeout influence | Check `UnwrapEnvelopeMessage(md).(NotInfluenceReceiveTimeout)` so marked payloads retain timeout exemption when raw, enveloped or sent through `RequestFuture`. Stop the active timer before dispatch for an influencing message. After normal dispatch return, rearm only when the current receive timeout remains positive and the payload influences it; preserve timeout changes made by the receiver. |
| Dispatch | Invoke `processMessage(md)` exactly once per accepted message in every metrics branch, retaining the original message/envelope rather than replacing it with the unwrapped payload. Preserve payload identity, headers, sender, middleware precedence, decorated context and default receive, including their existing message-context lifetime. |
| Eligibility and fallback | Require a `*Metrics` extension, `Config.MetricsEnabled` and `Metrics.Enabled()`. Missing instruments still dispatch normally. Record mailbox length only when the self reference resolves to `*ActorProcess`; failure of that assertion must not suppress dispatch or duration recording when instruments exist. |
| Observations | Preserve `protoactor_actor_mailbox_length` before dispatch and `protoactor_actor_messagereceive_duration` after normal return. Retain the timing interval around `processMessage`, seconds as duration units, common labels, and the post-dispatch `messagetype` label from `MessageName(md)`. Do not cache labels across these observations or alter instrument names. |
| Panic behavior | Duration recording and timer rearm are ordinary statements after dispatch, not deferred cleanup. A dispatch panic currently bypasses both. Preserve propagation to existing supervision; do not introduce recovery or deferred observations as part of extraction. |

## Evaluation that can support or reject extraction

Reuse [TestActorMetrics](../../../../actor/metrics_test.go), which waits for actor
processing with a WaitGroup and for termination with `StopFuture` before
collecting `ManualReader` observations. It verifies enabled mailbox and duration
metrics exist; it does not by itself prove exact labels, once-only delivery or
all fallback branches. Reuse
`TestReceiveTimeout_ExpiredCallbackOverlapsMessage` in
[revision-linked receive_timeout_test.go](https://github.com/asynkron/protoactor-go/blob/cd8ea39302509dfe6e3bb3ffc960aaa485c7c081/actor/receive_timeout_test.go#L59).
Its `raw`, `envelope` and `future` cases pause an expired callback before enqueue,
complete marked-message processing, then release the callback. They assert payload
identity, preserved headers and the expected sender (the future PID for
`RequestFuture`), exactly one `ReceiveTimeout` and consumed timeout state even
after replaying the tick. Callback barriers and FIFO status requests also protect
ordinary-message reset, cancel, rearm and stale-tick rejection. These are inspected
coverage contracts, not fresh execution results or proof of every invariant above.

For a future runtime candidate, inspect remaining owner-boundary coverage before
adding cases. Observe independently expected actor deliveries with metrics
enabled and disabled, including unavailable/missing-instrument fallback; check
middleware, decorated-context and default receive outcomes where a meaningful
gap remains. Preserve mailbox/duration observations, names and labels, timeout
outcomes and panic behavior. Use explicit readiness/completion and controlled
callback release, not sleeps, arbitrary speed thresholds, private helper call
counts or assertions about source shape. Add only independent missing behavior
coverage, without replaying the same scenario at multiple layers.

For any extraction, explicitly check that all three marked-payload cases retain
the pending timeout and original dispatch metadata, while ordinary traffic still
resets it. Reject a candidate that classifies the envelope itself or dispatches
only the unwrapped payload.

Support extraction only if a concrete diff makes metrics ownership easier to
review, leaves timeout order visible and preserves these observable outcomes
without weakening useful tests. Reject it if behavior changes, fallback or panic
semantics become implicit, or indirection outweighs the reduced branching.
No speedup, allocation improvement or current maintenance-cost measurement is
claimed. Any future performance claim needs separate evidence.

## Delivery and remaining decision

The original delivery added this proposal; fk602 corrects it in place after fk487.
Runtime code, APIs, dependencies, tests
and accepted ADR decisions are unchanged. No new ADR, rule, architecture shard
or proof script is required for this proposed evaluation. No Faktorial Runtime
Notes section was supplied. Review decides whether this is a useful evaluation
direction; accepting the document does not accept a future extraction.

Source and coverage claims were inspected without executing tests, lint,
typechecks, quality or benchmarks. Ordinary native `run-quality` targeting
review owns repository lint and full-suite verification through Windows
`make.cmd quality`, including Consul setup where required. Native acceptance
remains pending.
