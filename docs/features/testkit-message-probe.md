# TestKit message-probe reads and sender tracking

Feature **F16** lets test authors capture actor messages, check the next message
or fish for a match, and inspect the retrieved sender. This is background Go
library behavior with no UI or HTTP routes. The current story is
[F16-US1](user-stories/F16-US1.md); see the [inventory](README.md).

Reviewed against source on 2026-12-29, including merged change `f1d140ca`
(#1498). The adjacent [probe comparison](../testkit-probe-comparison.md) is
retained context, not a fresh execution receipt or a new .NET parity claim.

## Capture, reads and recovery

1. Construct `NewTestProbe` and spawn it once as an actor. `TestProbe.Props`
   enables mailbox barriers; manual actor Props wrapping the probe also supports
   ordinary message reads. The initial `Started` initializes Context and is
   hidden. Subsequent messages, including later `Started` values, are captured
   with their sender.
2. `GetNextMessage` blocks until one buffered entry is available or its timeout
   expires, then returns its payload and updates `Sender`. A nil sender clears
   the previous sender. `Context` panics before initial startup; after startup
   it returns the stored actor context.
3. `GetNextMessageOf[T]` consumes that same single entry and checks its type.
   `GetNextMessageWhere[T]` additionally checks a synchronous predicate. A type
   or predicate rejection returns an error but does not restore the entry;
   Sender still reflects the consumed entry.
4. `FishForMessage[T]` consumes and discards wrong types and rejected values
   until a match or its overall deadline. Only a match updates Sender.
   `FishForMessageOf[T]` accepts any value of the selected type. Entries after
   a match remain available for the next read.
5. `ExpectNoMessage` waits for a silence window. If an entry arrives, it consumes
   it and returns an error naming its type, without updating Sender. It is not
   a non-consuming peek. Zero timeout defaults to one second for these read,
   fishing and silence APIs; they are blocking functions, not async operations.

After a rejection or failed fishing attempt, consumed entries cannot be replayed
by the probe. Diagnose the error and arrange a new stimulus or explicitly read
the remaining entries. A timed-out read does not reset Sender. Predicates run
synchronously and must return; the timeout cannot interrupt a blocked predicate.
The 100-entry buffer can block Receive when full. This review makes no guarantee
for concurrent readers, context use from arbitrary goroutines, or buffer saturation.

Mailbox `Barrier`, `ExpectMessages` and `ExpectEmpty` observe processed mailbox
traffic independently of unread probe entries. In particular, `ExpectEmpty`
does not check or drain the probe buffer. They are an adjacent boundary, not a
substitute for `ExpectNoMessage`.

## Ownership and evidence

The [backend manifest](backend-entry-points.json) reuses the existing `testkit`
slice, preserving F9 condition/membership waits. It registers `NewTestProbe`,
`TestProbe.Props`, `TestProbe.Receive`, `TestProbe.Context`, `TestProbe.Sender`,
`TestProbe.GetNextMessage`, `TestProbe.ExpectNoMessage`, `GetNextMessageOf`,
`GetNextMessageWhere`, `FishForMessage` and `FishForMessageOf` as public Go ports.
Their owning source is [testprobe.go](../../testkit/testprobe.go).

The exact declarations below in [testprobe_test.go](../../testkit/testprobe_test.go)
are inspected Go test source, not executed results:

| Declaration | Evidence | Supported outcome |
| --- | --- | --- |
| `TestProbeSubsequentStartedMessages` | direct | Initial startup is hidden; later Started payloads and senders are retrieved; Context identifies the probe actor. |
| `TestProbeNextMessageMatching` | direct | Matching content succeeds; wrong types and rejected predicates consume only one entry and retain its sender; the next entry remains readable and clears Sender when nil. |
| `TestProbeFishForMessage` | direct | Fishing skips wrong types and rejected values, returns the matching sender, and preserves the entry after the match. |
| `TestProbeExpectNoMessage` | direct | Silence succeeds and an unexpected message produces a type diagnostic. |
| `TestProbeMailboxBarrierPreservesMessagesAndSenders` | technical | Mailbox counts and emptiness preserve unread probe entries and sender state. |

These tests protect observable owner-boundary behavior and are retained without
duplicate tests. Their deadlines bound hangs; the negative expectation's silence
window is part of that API's contract. Buffer capacity, pre-start panic, default
timeout duration, timeout sender preservation, silence-failure consumption and
the `FishForMessageOf` wrapper are source-reviewed without dedicated mapped
behavioral tests. Send/Request/Respond/RequestFuture behavior, concurrency,
saturation and EventProbe are outside this story's coverage.

Native feature validation checks metadata, paths, joins and ownership. Independent
candidate validation and ordinary native quality supply separate acceptance
evidence; structural validation does not establish runtime behavior.
