# Mailbox synchronization: Go and .NET

This inventory compares Go `e80f257d8e04b67f930bf860c91c625d921dd11c`
with .NET `6a5706283022e865f0e490e85ec7a7c5f4f891e0`. The Build checkout
advanced to Go `043b607b1713e936acdeb856754934a071eacb4f`; its intervening
change concerns remoting codecs and leaves the mailbox sources below unchanged.
The comparison is source-based; it does not claim that .NET tests were executed.

## Source keys

Go paths are relative to the repository root:

* G1: `testkit/testmailboxstats.go` — event callbacks, predicate notification,
  sender/receiver middleware, `WithMailboxStats`.
* G2: `testkit/mailbox_barrier.go` — `Barrier`, `MessageProcessed`, pending
  observations, interval assertions and `Snapshot`.
* G3: `actor/mailbox.go` — posting, `notifyProcessed`, invocation and priority.
* G4: `testkit/testprobe.go` — probe buffering, sender tracking and barrier APIs.

.NET links pin the exact inspected revision:

* [N1: TestMailboxStats.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.TestKit/TestMailboxStats.cs)
* [N2: DefaultMailbox.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Actor/Mailbox/DefaultMailbox.cs)
* [N3: MailboxStatisticsTests.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.Actor.Tests/Mailbox/MailboxStatisticsTests.cs)
* [N4: TestProbe.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.TestKit/TestProbe.cs)
* [N5: TestProbeAsyncTests.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.TestKit.Tests/TestProbeAsyncTests.cs)
* [N6: PropsTestMailboxStatsExtensions.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.TestKit/PropsTestMailboxStatsExtensions.cs)

## Behavior inventory and decisions

| Behavior | Go evidence | .NET evidence | Assessment and outcome |
| --- | --- | --- | --- |
| Attachment and event registration | G1 `WithMailboxStats`, `MailboxStarted`, `MessagePosted`, `MessageReceived`, `MailboxEmpty`; `TestMailboxStatsCapturesMessages` | N6 `WithTestMailboxStats`; N1 callbacks; N3 `GivenMailboxStarted_ShouldInvokeMailboxStarted`, user/system posted cases | Both attach statistics to an unbounded mailbox and retain start/post/receive/empty events. Keep existing Go props options and public slices. |
| Posting boundary and batches | G3 `notifyPosted`, `postUserMessage`, `PostSystemMessage` | N2 `PostUserMessage`, `PostSystemMessage` | Intentional Go deviation: callbacks precede enqueue, allowing pending registration before processing; .NET enqueues first. Go recursively expands batches to a bounded depth and also posts the original entry; .NET enqueues batch children and the original only for `IAutoRespond`, while reporting the original post. Preserve scheduling and batch behavior; counts follow actual Go queue entries rather than inferred .NET totals. |
| Successful invocation and predicate release | G3 `run`/`notifyProcessed`; G1 `MessageReceived`; `TestMailboxStatsCapturesMessages` | N2 `ProcessMessages` and its async `Await`; N1 `MessageReceived`; N3 `GivenNonCompletedUserMessage_ShouldInvokeMessageReceivedAfterCompletion` | Equivalent completion boundary: receive notification follows successful invocation (including awaited .NET tasks). Go's held-turn test checks no early notification and observes the recorded event after release. No runtime adjustment justified. |
| Failed invocation | G3 recovery skips `notifyProcessed`; G2 pending decrements only on completion | N2 exception paths; N3 completed/noncompleted user/system exception cases | Both omit receive notification after invocation failure. Go's pending accounting consequently retains the failed entry; it is not an eventual-delivery guarantee. Retain the documented limitation; do not make a barrier falsely declare failed work complete. |
| Predicate notification lifetime | G1 buffered `Reset` send; `TestMailboxStatsResetCoalescesWithoutBlockingProcessing` | N1 `ManualResetEventSlim.Set`, `WaitForResetAsync` | Intentional API difference: Go coalesces matches into one buffered token until consumed, then can signal again. .NET stays set until explicitly reset and permits multiple observers. Preserve Go consumption semantics and nonblocking processing. Clarify the exported field comment. |
| Receiver middleware | G1 `ReceiverMiddleware`, `WithReceiveStats`; `TestMailboxBarrierCountsIndependentlyOfReceiveAndSendStats` | N6 attaches mailbox statistics; N1 implements mailbox statistics | Go records receiver middleware before calling `next`; it is not a completion waiter. No direct receiver-middleware equivalent is established by N1/N6. Preserve existing usage; select `WithMailboxStats` for completion and queue assertions. Combining options can duplicate legacy events but not queue counts. |
| Processing barrier and interval | G2 hidden FIFO marker, serialized `Barrier`, `MessageProcessed`; `TestMailboxBarrierWaitsForUserAndSystemProcessing`, `TestMailboxBarrierDefinesIntervalAndEmpty` | N4 `ExpectEmptyMailboxAsync` uses a `Touch` request; N1 has predicate waiting | No direct hidden marker/count-interval equivalent in the inspected N1/N4 APIs. Go signals a successful barrier only when its marker reaches queue-aware completion after preceding invocation and all legacy receive callbacks. Preserve this stronger boundary. System priority remains intact; later system entries may overtake the marker, later user entries join the next interval. Markers stay out of actor Receive, event slices, counts and probe buffers. |
| Timeout, lifecycle and interval consumption | G2 single deadline, gate and cancelled marker; `TestMailboxBarrierTimeoutAndFailedAssertion`, `TestMailboxBarrierSerializesWithinTimeoutBudget`, suspension and synchronous dispatcher cases | N1 bounded predicate wait; N4 timeout/cancellation on request/read | No direct interval counterpart established in inspected .NET helpers. Go successful barriers consume their interval even on assertion mismatch; expired markers never consume it. A timeout includes serialization and dispatch; it cannot resume or stop an actor. Remove wall-clock speed assertions while retaining held-turn handshakes, timeout errors and subsequent interval checks. Harness deadlines detect hangs without asserting scheduler performance. |
| Queue state versus unread probe entries | G2 `Pending`, `ExpectEmpty`; G4; `TestMailboxBarrierDefinesIntervalAndEmpty`, `TestProbeMailboxBarrierPreservesMessagesAndSenders` | N4 `ExpectEmptyMailboxAsync` requests `Touched` then reads the next user entry as `Touch`; N5 empty/present cases | Intentional difference: Go observes posted entries awaiting completion, including active work and entries behind the marker in either queue. It preserves unread probe contents and last sender. .NET's check can fail because an unread probe message precedes `Touch`, consuming that message in the process. Do not copy probe consumption semantics. Future posts, detached asynchronous work and stashes are outside Go's observation. |
| Concurrent observation and waiting | G1 mutex; G2 `Snapshot`, serialized gate; `TestMailboxStatsConcurrent`, `TestMailboxBarrierConcurrentSnapshotsAndQueueCategories`, `TestMailboxBarrierConcurrentCallersConsumeIntervalOnce` | N1 `ConcurrentQueue` snapshots and sticky event | Both support safe event observation through snapshots. Go additionally serializes barriers so simultaneous successful callers consume each interval once, with unspecified caller order. Add independent multi-caller coverage; retain existing callback/snapshot race coverage. Direct concurrent reads of Go's legacy slices require external exclusion. Message values themselves are shared, not deep-copied. |

## Release boundaries and verification

`Reset` means that the predicate matched a recorded receive. In mailbox mode
the invocation has returned, but subsequent statistics callbacks and queue-aware
completion may still be pending. `Barrier` uses the later completion boundary;
its snapshot is fixed before waking its caller. Neither means the mailbox will
remain empty after another producer posts. One collector belongs to one actor;
an actor must not wait on its own barrier.

No production synchronization defect was confirmed by this comparison. The
changes preserve existing APIs and runtime behavior, improve the notification
contract comment, strengthen held-invocation/coalescing/concurrent-barrier tests,
and remove three scheduler-speed assertions. Existing owner-boundary tests
continue to cover callback order, actual queue classification, pending state,
timeouts, snapshots and probe preservation instead of duplicating those cases.

Acceptance belongs to Faktorial's native `run-quality` gate (`.\make.cmd quality`
on Windows), not this source inventory. The maintained gate includes lint,
actor/testkit race tests with `-count=1`, and full module test suites with service
readiness, including Consul 1.21.4. This document records no passing execution
result; review must use the native candidate receipt and report blocked phases
explicitly. No new dependency, runtime configuration, architectural decision or
separate code-proof script is required.
