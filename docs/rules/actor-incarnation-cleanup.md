# Close actor resources at the incarnation boundary

An actor implementing `io.Closer` owns resources for one incarnation, even
when its PID survives a restart. Finish child termination before closing it,
and finish successful cleanup before producing its replacement. Close is
mailbox-owned and synchronous; it must not wait for work on that mailbox.

Mark cleanup attempted before invoking user code. Errors, panics, repeated
teardown and failed replacement production must not close that incarnation
again. Reset the marker only after a new actor has been produced successfully.
Cleanup failure stops recovery without producing another actor. Do not retry a
failed Close automatically or hide it from the system logger.

Exercise ordering and re-entry through actual actor mailboxes with explicit
dispatch completion, including actors without cleanup. Avoid sleep-based
absence assertions. See [ADR 0013](../adrs/0013-supervision-parity-and-incarnation-cleanup.md)
and `TestActorCleanupOrdering`, `TestActorCleanupFailureStopsWithoutReplacement`
and `TestActorCleanupReplacementProducerFailure` in
`actor/supervision_lifecycle_test.go`.
