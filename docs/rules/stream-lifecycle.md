# Separate delivery state from resource lifetime

Pausing a subscription does not release its registration. Unsubscribe must
validate membership and remove the registration independently of its active
flag. Clear vacated container references, but preserve immutable callback data
needed by in-flight publish snapshots. Reentering a synchronous event callback
must not require a lock still held by its publisher.

An actor stop request is asynchronous. Before closing a channel that an actor
can send to, cancel blocked delivery and join actual actor termination. Use the
native watch/termination protocol; a timeout alone is not evidence that the
producer is finished. Serialize the whole close operation so every concurrent
caller observes its completion. Preserve normal channel capacity/backpressure
and document whether pending messages can be discarded during shutdown.

Protect these contracts through public membership/delivery and output closure /
actor termination observations. Use readiness signals and join participants;
do not substitute sleeps, GC timing, or arbitrary performance thresholds.
