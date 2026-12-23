# Cancellation must serialize with timer rearm

For callback-based repeating timers, serialize the cancellation decision and
timer rearm under the same synchronization owner. Checking cancellation before
delivery alone is insufficient: cancellation may stop an already fired timer
while delivery subsequently rearms it.

Publish the timer before an immediate callback can use it. Keep user delivery
outside the synchronization boundary so delivery can cancel its own schedule.
Cancellation need not join an admitted callback or retract queued messages.

Protect the resource contract with controlled callback progress and observation
of the actual timer lifecycle. Silence or delivery counts alone cannot detect
a cancelled timer that remains armed but suppresses its next delivery. Use virtual
time for cadence contracts rather than machine-speed thresholds.

Applied in `scheduler/timer.go`; see
`docs/compliance/scheduler-performance-audit.md` (fk58).
