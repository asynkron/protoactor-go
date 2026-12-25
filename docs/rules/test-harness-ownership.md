# Own benchmark work through completion and cleanup

Benchmark harnesses must stop and join their sender loops before releasing the
transport they use. Prefer synchronous work with context cancellation over a
shared stop flag. Operations without context support need their own bounded
timeout; a goroutine around an operation does not make it cancellable.

Spawn recursive workloads through the actor's context when the parent owns the
tree. Stop the tree and wait for cleanup between iterations. ActorSystem.Shutdown
alone signals system shutdown; it is not a substitute for stopping owned actors.
Keep profile files open until profiling stops, then close them on every return.
Return setup, workload and cleanup errors before exiting the program.

Remote teardown must order watch registration before stopping the peer actor.
Sending Watch through one asynchronous actor and Stop directly through another
path does not establish that order. The remote benchmark enqueues the existing
Watch and Stop messages through the same transport writer and waits for the
termination future; no sleep or longer timeout substitutes for ordering.

Report completed workload only. Keep setup, teardown and progress logs outside
throughput timing and document whether profiles include those costs. Check small
known workload results and explicit completion/cancellation signals in tests;
never equate machine speed or a guessed sleep with correctness. Test wait helpers
must return after reporting their timeout.

Root Go package patterns do not cross nested module boundaries. Add a changed
harness module explicitly to the existing native quality owner when its tests
must protect the delivery. Keep service and unselected module gaps explicit;
do not execute interactive example programs as a substitute for regression tests.

Likewise, an opt-in build tag does not run as part of ordinary root tests.
When cross-runtime execution is required, select its live fixture explicitly
inside canonical quality, pin the peer revision, and fail on missing or skipped
execution. Keep Go-only wire evidence separate from a real peer's completion.
