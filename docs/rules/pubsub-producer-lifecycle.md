# Pubsub producer lifecycle

Owner: `cluster/pubsub_producer.go`.

- Change a condition-variable wait predicate and signal its waiter under the
  same mutex. Queue admission and completion must share that mutex so shutdown
  cannot drain before an admitted writer commits its message.
- Stop admission before draining pending work. Settle each admitted receipt once;
  publish error/cancellation state before closing its completion signal.
- Select owned retry delays against producer cancellation. A custom publisher or
  error callback must still return cooperatively; do not promise forced shutdown.
- Compact cancelled messages stably and clear discarded references. Preserve the
  batch order and the matching receipt-to-message relationship.
- Protect these observable contracts at the producer boundary using explicit
  publisher gates and quiescence, rather than sleeps or machine-speed assertions.
  Keep execution with the native quality verifier.

Rationale and limits: [fk56 bounded audit](../compliance/pubsub-performance-audit.md).
