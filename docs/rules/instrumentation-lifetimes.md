# Synchronize instrumentation ownership and observe completion

Protect registry reads and writes with the same synchronization. Release registry
locks before invoking a logger or another user-supplied callback: handlers may
block or reenter the registry. Preserve first-registration-wins identity,
including a registered nil value.

Keep live tracing spans in actor context extensions, without PID registries.
Access extension collections only on their owning actor. Share a synchronized
shutdown slot with children rather than reading a parent's mutable context.
End receive spans and clear active state during panic unwinding as well as
normal return. A normal stopping span covers child termination and Stopped
delivery; actor extension finalization must finish it even if middleware filters
Stopped. A failed stopping handler releases it during unwinding. Callers own
fallback spans created outside an active instrumented handler.

Copy envelopes as well as headers before propagator injection. Replacing Header
on a caller-owned envelope still mutates caller-owned state. Propagate only
metadata selected by installed middleware; root local headers do not imply
arbitrary forwarding. See [extension finalization](../adrs/0002-actor-extension-finalization.md)
and the [OpenTelemetry usage guide](../../actor/middleware/opentelemetry/README.md).

Instrumentation tests must observe the handler running before asserting cleanup.
Use the real middleware with a synchronous downstream callback and the SDK's
finished/exported spans for panic lifecycle coverage. Keep actor integration
coverage for propagation, isolation, restart and middleware ordering. An empty
global map immediately after an asynchronous Stop is not completion evidence.
Collect future metrics after Result, whose completion contract includes metric
recording, rather than after an arbitrary sleep.
