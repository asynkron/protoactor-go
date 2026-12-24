# Envelope-aware priority scheduling

Feature **F4** lets an actor application developer prioritize pending user work
while preserving the payload, sender and headers carried by an envelope. This
is background Go library behavior with no HTTP routes or standalone UI. The
current story is [F4-US1](user-stories/F4-US1.md); see the [inventory](README.md)
for manifests and identity policy.

Reviewed against source on 2026-12-24, including merged change `94d14608`.

## Selection and queue behavior

Before spawning, select `actor.WithMailbox(actor.UnboundedPriority())` on the
actor's Props, or use `actor.WithMailbox(actor.UnboundedPriorityMpsc())` for
the MPSC backend. These mailbox producers install a priority user queue and a
separate system-message queue. System messages are outside the user-priority
ordering described here. The queue constructors `NewPriorityGoringQueue()` and
`NewPriorityMpscQueue()` also expose this behavior directly.

For explicit priority, the message payload implements `PriorityMessage` with
`GetPriority() int8`. On enqueue:

- Raw messages and the immediate payload of one `*MessageEnvelope` are inspected
  for `PriorityMessage`.
- Priorities below 0 become 0; priorities above 7 become 7. A payload without
  `PriorityMessage` uses default priority 4.
- The original item is queued, so an envelope retains its identity, payload,
  sender and headers rather than being replaced by the inspected payload.

Each dequeue checks priority 7 down to 0 and returns the first available item.
Within one priority the underlying queue's ordering applies; both supplied
backends retain FIFO in the reviewed sequential enqueue-then-drain scenario.
An empty queue returns nil. For example, pending priorities 0, 4 and 7 drain as
7, 4, 0, including when those messages are singly wrapped pointer envelopes.

## Ownership and limits

The existing `actor-runtime` slice owns these Go entry points in the
[backend manifest](backend-entry-points.json):

| Source | Responsibility |
| --- | --- |
| [unbounded_priority.go](../../actor/unbounded_priority.go) | `NewPriorityGoringQueue`, `NewPriorityMpscQueue`, `UnboundedPriority`, `UnboundedPriorityMpsc` construct the supported queues and mailboxes. |
| [props_opts.go](../../actor/props_opts.go) | `WithMailbox` registers the selected mailbox producer on Props. |
| [priority_queue.go](../../actor/priority_queue.go) | `PriorityMessage`, `priorityQueue.Push` and `priorityQueue.Pop` own defaulting, clamping, priority selection and original-item storage. |
| [message_envelope.go](../../actor/message_envelope.go) | `UnwrapEnvelopeMessage` recognizes only `*MessageEnvelope` and unwraps one level. |

Nested pointer envelopes and value envelopes are not recursively priority-aware.
Use a single pointer envelope whose immediate payload supplies the intended
priority. Configure the mailbox before spawning; using another mailbox does not
select these priority semantics. Out-of-range priorities are clamped rather than
rejected. There is no queue retry policy or starvation recovery: a continuing
supply of higher-priority messages can defer lower priorities. This inventory
does not promise preemption of an executing actor message, actor-level delivery
order, fairness, concurrency behavior, latency or remote transport behavior.

The existing [mailbox envelope rule](../rules/custom-mailbox-envelopes.md)
retains the shallow-inspection and original-item preservation contract.

## Reviewed evidence

The Go declaration
[`TestPriorityQueueOrdering`](../../actor/priority_queue_test.go) is direct
story evidence at the queue boundary. It constructs both production backends,
enqueues a fixed set of raw or mixed pointer-envelope messages, and compares
dequeues against a literal expected order. It covers default priority 4, clamped
low/high values, descending priorities and FIFO within each priority. For wrapped
items it asserts the same envelope and payload, the original sender and header
values; it also checks nil after draining.

These synchronous checks use no timing thresholds or sleeps. Keep the existing
owner-boundary coverage; documentation needs no duplicate behavior test. The
test was inspected as source, and no executed result is claimed here. Mailbox
registration and shallow unwrapping are source-reviewed; actor delivery,
concurrent scheduling, nested/value-envelope cases and fairness are not mapped
to executed evidence by this entry. Native manifest validation checks metadata,
paths, joins and ownership; independent candidate validation and ordinary native
quality provide separate acceptance evidence.
