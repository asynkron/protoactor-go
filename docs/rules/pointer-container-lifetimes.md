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
