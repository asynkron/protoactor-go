# Release references in reusable pointer containers

When removing entries from a pointer-bearing slice that retains its backing
storage, clear every vacated slot before shortening the slice. Swap removal
must nil the former last slot after moving its survivor. Clear must zero the
live entries before reslicing to zero. Preserve the container's identity,
aliasing and concurrency contracts; adding a copy or lock is not required
merely to release an obsolete reference.

A PID can cache a Process, so keeping a removed PID can retain a mailbox and
actor context as well as its identity. The same ownership concern applies to
queued payloads and function closures. Capacity retention is distinct from
payload retention.

Protect the release invariant at the owning container with deterministic
slot/reference observations and membership/reuse behavior. Do not rely on GC
timing, finalizer deadlines or a global allocation threshold. PIDSet's
Remove/Clear tests observe its existing borrowed Values storage; Behavior and
the internal MPSC/ring queues also clear consumed entries.

Cluster test fixtures likewise release vacated member references on removal
and shutdown. Their GetMembers method returns borrowed storage; the fixture
regression checks that storage together with surviving membership, without
depending on garbage collection or a particular slice capacity.

Persistence deletion must also release obsolete payloads without renumbering
surviving events. When replay callbacks may mutate the provider, capture a stable
view under its lock and invoke callbacks after unlocking. Do not retain entries
merely to answer missing-state reads. InMemoryProvider copies surviving event
references on deletion and copies a replay view before calling user code.

Bound asynchronous admission before spawning work; an unbounded mailbox or a
goroutine per pending item merely moves retention to another owner. A recovery
barrier must belong to the shared provider when an actor replacement obtains a
new state. Cancellation must release a timer's owned waiter or avoid owning one;
stopping a timer alone does not wake a goroutine receiving from its channel.
Cancel an actor incarnation's timer on Restarting, not only Stopped: replacement
creates a new actor instance without a Stopped notification to the old one.
