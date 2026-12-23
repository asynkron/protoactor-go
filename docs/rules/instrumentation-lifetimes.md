# Synchronize instrumentation ownership and observe completion

Protect registry reads and writes with the same synchronization. Release registry
locks before invoking a logger or another user-supplied callback: handlers may
block or reenter the registry. Preserve first-registration-wins identity,
including a registered nil value.

Tie active tracing state to the actual actor PID object, not just its address and
ID, which can coincide across actor systems. End receive spans and remove active
state during panic unwinding as well as normal return. A normal stopping span
lives until Stopped; a failed stopping handler must release it during unwinding.
Callers own fallback spans created outside an active instrumented handler.

Instrumentation tests must observe the handler running before asserting cleanup.
Use the real middleware with a synchronous downstream callback and the SDK's
finished/exported spans for panic lifecycle coverage. Keep actor integration
coverage for propagation, isolation, restart and middleware ordering. An empty
global map immediately after an asynchronous Stop is not completion evidence.
Collect future metrics after Result, whose completion contract includes metric
recording, rather than after an arbitrary sleep.
