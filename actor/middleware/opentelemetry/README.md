# OpenTelemetry middleware

Install tracing on spawned actors and sender middleware on an external root to
continue a trace received from an HTTP request or another external source:

```go
otel.SetTextMapPropagator(propagation.TraceContext{})
root := actor.NewRootContext(system, nil).
    WithHeaders(map[string]string{
        "traceparent": request.Header.Get("traceparent"),
        "tracestate": request.Header.Get("tracestate"),
        "request-source": "http",
    }).
    WithSenderMiddleware(opentelemetry.SenderMiddleware()).
    WithSpawnMiddleware(opentelemetry.TracingMiddleware())

pid := root.Spawn(props)
root.Request(pid, message)
// RequestFuture continues the same external trace:
future := root.RequestFuture(pid, message, time.Second)
_ = future
```

Configure an OpenTelemetry tracer provider as usual. The example uses the actor,
middleware/opentelemetry, time, otel and otel/propagation packages. Configure the
global propagator before processing messages; a composite propagator can also
carry baggage when desired.

`WithHeaders` exposes local metadata through `MessageHeader()`; the root does
not automatically copy arbitrary headers to outgoing envelopes. Propagation is
opt-in: sender middleware extracts and injects only the configured OpenTelemetry
context. In this example, `request-source` stays local to the root.
`TracingMiddleware` installs sender, receiver and spawn middleware for the
spawned actor and its descendants; it does not install sender middleware on the
external root itself.

Each receive span's context becomes the message-local context for subsequent
sends. Middleware copies both the envelope and its headers before injection.
Unrelated outgoing envelope headers, the message and sender are preserved.
Caller-owned envelopes and reused header maps are not changed. Do not mutate
caller-owned headers concurrently with sending.

`GetActiveSpan(ctx)` exposes the current receive span from inside the owning
actor's handler. Middleware ends this span. If no receive span is available, the
API creates a fallback span that the caller must end.

Shutdown spans cover Stopping, child termination and Stopped delivery. Actor
context extensions own the live spans; actor finalization releases shutdown
state even when earlier receiver middleware filters Stopped. A panicking
Stopping handler ends its spans during unwinding. Restart consumes no old
startup parent span and does not finalize the actor's extensions.
