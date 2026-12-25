# Proposal: evaluate actor receive metrics ownership

Status: proposed for evaluation; no runtime change or accepted ADR.
Owner: `actor.actorContext`.
Task: fk329, Architecture Proposals, 2026-12-25.

## Evidence and scope

The closed fk324 Project Health review nominated this maintainability concern
at source revision `bdaa0395d9ca1de5edb2690c48ea93b74dcdeb17`. Its Build Update
records source verification of `InvokeUserMessage`, not a demonstrated runtime
defect. Published complexity measurements belonged to the older revision
`30e362a5340f07d7ca9a47cfc574b08203d292ac`, generated
`2026-12-25T13:54:38.318619898Z`, with Go-version, Makefile-parser and unavailable
Git-evidence warnings. They guided inspection; they are not current measurements
or evidence that extraction improves performance.

Investigation's live gopls returned complete bodies at
`a954cc15a8b8c108cdda00fcfca62a7cc10f6705`. Build rechecked the same unchanged
source revision:
[InvokeUserMessage](https://github.com/asynkron/protoactor-go/blob/a954cc15a8b8c108cdda00fcfca62a7cc10f6705/actor/actor_context.go#L551)
owns stopped-message rejection, timeout-generation filtering, timer stop/rearm,
optional metrics lookup and three branches calling `processMessage`.
[processMessage](https://github.com/asynkron/protoactor-go/blob/a954cc15a8b8c108cdda00fcfca62a7cc10f6705/actor/actor_context.go#L605)
selects receiver middleware, decorated-context receive or default receive.
The concern is that changes to optional metrics share control flow with timeout
orchestration. Maintenance cost and the benefit of extraction remain hypotheses;
no correctness or performance regression is established.

The bounded existing-work check found no owner for this boundary.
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
| Timeout influence | Preserve the current `NotInfluenceReceiveTimeout` check on the supplied message. Stop the active timer before dispatch for an influencing message. After normal dispatch return, rearm only when the current receive timeout remains positive and the message influences it; preserve timeout changes made by the receiver. |
| Dispatch | Invoke `processMessage` exactly once per accepted message in every metrics branch. Preserve middleware precedence, envelope handling, decorated context and default receive, including their existing message-context lifetime. |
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
[receive_timeout_test.go](../../../../actor/receive_timeout_test.go): explicit
callback barriers and FIFO status requests protect stale timeout handling across
reset, cancel and rearm. Existing coverage is the starting point, not grounds
to claim every invariant above is already asserted.

For a future runtime candidate, inspect remaining owner-boundary coverage before
adding cases. Observe independently expected actor deliveries with metrics
enabled and disabled, including unavailable/missing-instrument fallback; check
middleware, decorated-context and default receive outcomes where a meaningful
gap remains. Preserve mailbox/duration observations, names and labels, timeout
outcomes and panic behavior. Use explicit readiness/completion and controlled
callback release, not sleeps, arbitrary speed thresholds, private helper call
counts or assertions about source shape. Add only independent missing behavior
coverage, without replaying the same scenario at multiple layers.

Support extraction only if a concrete diff makes metrics ownership easier to
review, leaves timeout order visible and preserves these observable outcomes
without weakening useful tests. Reject it if behavior changes, fallback or panic
semantics become implicit, or indirection outweighs the reduced branching.
No speedup, allocation improvement or current maintenance-cost measurement is
claimed. Any future performance claim needs separate evidence.

## Delivery and remaining decision

This delivery adds one proposal only. Runtime code, APIs, dependencies, tests
and accepted ADR decisions are unchanged. No new ADR, rule, architecture shard
or proof script is required for this proposed evaluation. No Faktorial Runtime
Notes section was supplied. Review decides whether this is a useful evaluation
direction; accepting the document does not accept a future extraction.

Source and coverage claims were inspected without executing tests, lint,
typechecks, quality or benchmarks. Ordinary native `run-quality` targeting
review owns repository lint and full-suite verification through Windows
`make.cmd quality`, including Consul setup where required. Native acceptance
remains pending.
