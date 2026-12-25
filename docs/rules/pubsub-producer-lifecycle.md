# Pubsub lifecycle

Owners: `cluster/pubsub_producer.go`, `pubsub_publisher.go`,
`pubsub_delivery.go` and `pubsub_topic.go`.

- Change a condition-variable wait predicate and signal its waiter under the
  same mutex. Queue admission and completion must share that mutex so shutdown
  cannot drain before an admitted writer commits its message.
- Stop admission before draining pending work. Settle each admitted receipt once;
  publish error/cancellation state before closing its completion signal.
- Select owned retry delays against producer cancellation. A custom publisher or
  error callback must still return cooperatively; do not promise forced shutdown.
- Propagate publisher cancellation through request waiting and identity lookup,
  not just an entry check. Preserve legacy interfaces through optional context
  support, document cooperative limits, and never describe cancellation as
  retracting messages that were already dispatched.
- Dispatch on the delivery actor's mailbox and collect pending acknowledgements
  with reentry. Test later batch dispatch while the earlier acknowledgement is
  explicitly held; do not use elapsed-speed assertions.
- Treat timeouts as uncertain delivery, not permission to erase subscriptions.
  Remove PIDs only on trusted unreachable-address/departure evidence and persist
  through the rollback-aware topic owner. Preserve virtual identities and valid
  clients absent from the topology. Consume registered watch notifications on
  the topic mailbox; raw endpoint events can refer to an older connection and
  must pass remote-owner validation. A failed cleanup save must not spin by
  immediately rewatching a dead actor.
- Compact cancelled messages stably and clear discarded references. Preserve the
  batch order and the matching receipt-to-message relationship.
- Protect these observable contracts at the producer boundary using explicit
  publisher gates and quiescence, rather than sleeps or machine-speed assertions.
  Keep execution with the native quality verifier.

Rationale and limits: [fk56 bounded audit](../compliance/pubsub-performance-audit.md).
Delivery and cancellation comparison:
[fk307](../compliance/pubsub-delivery-parity.md) and
[ADR 0011](../adrs/0011-pubsub-delivery-lifetimes.md).
