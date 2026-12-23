# Overflow-safe round-robin indexing

Keep wrapping atomic selection counters unsigned. Compute the remainder in an
unsigned type wide enough to hold both the counter and the member count before
using it as a slice index. Converting the counter to `int` before the remainder
can produce negative indexes on 32-bit Go even when the counter is unsigned.

For `cluster.SimpleRoundRobin`, ordinary rotation starts at the second member;
full unsigned wrap restarts the modulo sequence at zero. Empty membership returns
an empty address and singleton membership always returns that member's address.
Counter atomicity does not synchronize changes to membership.

Protect boundary behavior with deterministic member-address assertions, including
three members at the former signed boundary and at unsigned wrap. Seed the
counter before selection rather than depending on elapsed time or billions of
calls. The owning regression is `TestSimpleRoundRobinSelection` in
`cluster/round_robin_test.go`.
