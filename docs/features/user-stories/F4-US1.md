# F4-US1: Preserve payload priority and metadata through an envelope

Feature: [F4 — envelope-aware priority scheduling](../envelope-priority.md).
Status: **current**. Role: actor application developer.

As an actor application developer, I want to select a priority mailbox and send
raw or singly wrapped priority messages so pending higher-priority work drains
first while the envelope retains its payload, sender and headers.

## Preconditions and flow

1. Implement `PriorityMessage` (`GetPriority() int8`) on payloads that need an
   explicit priority. Non-priority payloads use 4.
2. Before spawning, select `WithMailbox(UnboundedPriority())` or
   `WithMailbox(UnboundedPriorityMpsc())` on actor Props.
3. Send raw messages or one `*MessageEnvelope` containing the payload, sender
   and headers. The user queue inspects only the immediate payload.
4. The queue clamps explicit priority to 0–7 and stores the original item.
   Drain pending items from highest priority to lowest, retaining FIFO within
   each priority in the supplied backends.

Expected outcome: singly wrapped and raw priority payloads use the same
scheduling priority. A dequeued envelope is the original envelope with its
payload, sender and headers intact. At the direct queue boundary, callers can
use `NewPriorityGoringQueue()` or `NewPriorityMpscQueue()` to observe these
enqueue-then-drain semantics; an empty queue returns nil.

## Failure, recovery and evidence

Out-of-range priorities are clamped to 0 or 7 rather than rejected. Nested
pointer envelopes and value envelopes are not recursively unwrapped. Use a
single pointer envelope and select the supported mailbox before spawning if
these semantics are required. System messages use a separate queue. Higher
priorities can defer lower priorities indefinitely; there is no starvation
recovery or fairness guarantee.

The [feature page](../envelope-priority.md) records owning source, registered
Go APIs and limits. The [story manifest](features.json) maps framework `go`,
`actor/priority_queue_test.go`, declaration `TestPriorityQueueOrdering`, as
direct evidence for literal dequeue order, defaults, clamping, FIFO and original
envelope metadata across both backends. This is inspected test source, not an
execution receipt. Actor delivery, concurrency, fairness and nested/value-envelope
cases are outside mapped execution evidence. Candidate manifest validation and
ordinary native quality remain separate acceptance checks.
