# 0002: Finalize actor context extensions after Stopped delivery

Status: Accepted

## Context

OpenTelemetry shutdown spans must cover the interval from Stopping through
child termination and Stopped delivery. Receiver middleware can filter Stopped,
so middleware alone cannot guarantee cleanup. A PID registry retains terminated
actors, and ending shutdown at Stopping return drops the child shutdown interval.

## Decision

Allow context extensions to implement ctxext.ContextExtensionFinalizer.
The actor invokes ContextExtensions.Finalize after Stopped delivery, before
notifying watchers and the parent. A defer around delivery also releases
resources if the Stopped handler panics. The collection detaches its extensions
before invoking finalizers, so repeated finalization does not repeat cleanup.
Finalizers run synchronously on the owning actor and must not panic. Restart
does not finalize extensions.

OpenTelemetry stores receive spans in each actor's extension. At spawn, the
child receives its own extension and a reference to the parent's synchronized
shutdown slot. Children never read another actor's extension collection or
active span field. Header propagation uses the configured propagator and
message-local envelope/header copies; it requires no global span registry.

## Consequences

Shutdown cleanup survives receiver filtering without changing uninstrumented
message delivery. The optional finalizer interface is additive. Extensions are
released only at termination, and cannot be retrieved after finalization.
Middleware cleanup and finalization share an idempotent shutdown-slot drain.
The parent shutdown span remains open until children have finalized.

The existing actor behavior when a lifecycle handler panics is preserved:
cleanup is guaranteed, but this hook does not change supervision or guarantee
watcher notification after a panic in Stopped.

## Verification

The OpenTelemetry recorder tests cover normal and filtered Stopped delivery,
repeated stops, blocked child shutdown, startup linkage, handling and Stopping
panics, restart and concurrent actor systems. Canonical native quality owns
execution, including reporting the task's requested race, lint and Consul
suite evidence.
