# TestKit message and event probe comparison

## Revisions and scope

This fk310 comparison uses Go baseline
`30e362a5340f07d7ca9a47cfc574b08203d292ac` and .NET
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`, the Product Info comparison revision
identified in Investigation. The Go probe files are unchanged since the
Investigation revision `e80f257d8e04b67f930bf860c91c625d921dd11c`.
Candidate changes and regression cases below are in the commit containing this
document. This is a bounded comparison, not a claim about future .NET releases.

Pinned source references:

- [Go message probe][go-message] and [baseline message tests][go-message-tests].
- [Go event probe][go-event] and [event tests][go-event-tests].
- [.NET message probe][net-message] and [message regression tests][net-tests].
- [.NET event probe][net-event].

## Behavior and outcome

| Behavior | Go source and candidate coverage | Pinned .NET counterpart | Judgment and outcome |
| --- | --- | --- | --- |
| Initial and subsequent startup messages | `TestProbe.Receive`; `TestProbeSubsequentStartedMessages` | `TestProbe.ReceiveAsync`; `SubsequentStartedMessages_are_enqueued` | Adapted: hide initial startup only; capture later `Started` payloads and senders. |
| Next-message type and contents | `GetNextMessageOf`, `GetNextMessageWhere`; `TestProbeNextMessageMatching` | `GetNextMessageAsync<T>` overloads; `GetNextUserMessageAsync_returns_message` | Equivalent: consume one entry; reject wrong type or predicate. |
| Fishing | `FishForMessage`; `TestProbeFishForMessage` | `FishForMessageAsync<T>`; `GetNextMessageAsync_with_predicate_returns_specific` | Equivalent: skip mismatches; return matching contents and sender. |
| Sender tracking | `GetNextMessage`, `setSender`, `Sender`; matching, fishing and barrier tests | `ReceiveNextAsync`, `Sender` | Equivalent: next reads update sender even on mismatch; fishing updates on match. |
| Negative expectations and feedback | `ExpectNoMessage`; `TestProbeExpectNoMessage`, matching tests | `ExpectNoMessageAsync`, typed/predicate checks | Equivalent: silence succeeds; unexpected-message errors identify type; predicate failures identify the condition. |
| Event type and predicate checks | `NewEventProbe`, `NewEventProbeWhere`; `TestEventProbeMatchesTypeBeforeWait`, `TestEventProbeMatchesPredicate` | `EventProbe<T>.Expect<TE>` overloads | Equivalent matching intent; Go keeps the first match and last unmatched event rather than a queue. |
| Test-bound subscription lifetime | `NewEventProbeWhere`, `Close`, `Wait`; `TestEventProbeTestCleanupWithoutWait` | `EventProbe<T>` constructor and `Stop` | Go automatically registers cleanup. .NET requires explicit `Stop`; no automatic test-cleanup counterpart appears in this helper. Retain Go behavior. |
| Event failures and concurrent cleanup | `TestEventProbeFailureReports`, `TestEventProbeCleanupWithCapturedPublish`, `TestEventProbeCloseDuringPredicate`, recorded-match and concurrent cleanup tests | `Stop`, `NotifyChanges` | Go supplies bounded waiting and error identity. Retain existing coverage for cancellation, captured callbacks, idempotent cleanup and preservation of a recorded match. |

Candidate tests are in [testprobe_test.go](../testkit/testprobe_test.go) and
[eventprobe_test.go](../testkit/eventprobe_test.go). No event implementation
change or duplicate event regression is needed.

## Intentional Go differences and compatibility

Go exposes synchronous generic functions returning errors; .NET uses async
methods and exceptions. Go message storage is bounded at 100 entries; .NET's
channel is unbounded. Go's context accessor panics before startup; .NET waits
briefly. Cancellation, watch helpers and user/system-specific reads are outside
this adaptation. Public Go signatures and manual spawning remain supported.

Go event probes are one-shot and retain bounded diagnostic state. .NET can queue
events and install sequential expectations. Go additionally accepts a cleanup
registrar and supports cancellation/error identity and repeated retrieval of a
recorded match; this pinned .NET event helper has no direct equivalents for those
APIs. Subscribe before triggering the action in both implementations. There is
no event sender contract: events here are published values, not actor envelopes.

Go mailbox barriers remain separate from unread probe messages. Existing
`TestProbeMailboxBarrierPreservesMessagesAndSenders` covers counts, sender
preservation and unread-message preservation; the comparison does not redesign
that API.

## Test value and verification ownership

`TestProbeNextMessageMatching` replaces the isolated hello-message and sender
smoke tests with ordered checks of successful contents, type/predicate rejection,
sender identity and the next unread entry. The old sender actor sent on every
lifecycle callback; custom-sender envelopes now supply deterministic identity.
Fishing coverage now includes both kinds of mismatch and the entry after the
match. Touched tests stop the probe and shut down the actor system with
`t.Cleanup`. Timeouts guard hangs; the negative expectation's silence window is
the behavior under test. Existing event cleanup cases remain the owning proofs.

A bounded naming scan of `actor`, `remote`, `cluster` and `testkit` found
conventional short names such as `ctx`, `msg` and `res`; no cross-package rename
is warranted. New touched test variables use descriptive message names. Exported
signatures are unchanged and the probe comment now states the startup exception.

Formatting and `git diff --check` are agent-owned checks. Execution belongs to
Faktorial's native `run-quality` targeting review, using Windows
`.\make.cmd quality`. As documented in [canonical quality](../internal/quality/README.md),
that gate includes the same revive lint as `make lint`, uncached TestKit race
tests (`go test -race ./testkit -count=1` acceptance), and uncached full root-module
tests (`go test ./... -count=1` acceptance). The gate owns local service readiness
and Consul 1.21.4 dev-mode startup when needed, plus other integration services.
No helper outside TestKit changed. No tests, lint or quality were executed in the
Build agent session; verifier results and any service-blocked execution must be
read from the native run rather than inferred from source inspection.

[go-message]: https://github.com/asynkron/protoactor-go/blob/30e362a5340f07d7ca9a47cfc574b08203d292ac/testkit/testprobe.go
[go-message-tests]: https://github.com/asynkron/protoactor-go/blob/30e362a5340f07d7ca9a47cfc574b08203d292ac/testkit/testprobe_test.go
[go-event]: https://github.com/asynkron/protoactor-go/blob/30e362a5340f07d7ca9a47cfc574b08203d292ac/testkit/eventprobe.go
[go-event-tests]: https://github.com/asynkron/protoactor-go/blob/30e362a5340f07d7ca9a47cfc574b08203d292ac/testkit/eventprobe_test.go
[net-message]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.TestKit/TestProbe.cs
[net-tests]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.TestKit.Tests/TestProbeAsyncTests.cs
[net-event]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/EventStream/EventProbe.cs
