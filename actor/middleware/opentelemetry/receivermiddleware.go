package opentelemetry

import (
	"context"
	"fmt"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ReceiverMiddleware extracts incoming trace context and exposes each new receive
// span through message-local headers and the actor's context extension.
func ReceiverMiddleware() actor.ReceiverMiddleware {
	return func(next actor.ReceiverFunc) actor.ReceiverFunc {
		return func(c actor.ReceiverContext, envelope *actor.MessageEnvelope) {
			state := ensureSpanState(c)
			propagator := otel.GetTextMapPropagator()
			ctx := propagator.Extract(context.Background(), messageEnvelopeCarrier{envelope})
			name := fmt.Sprintf("%T/%s", c.Actor(), actor.MessageType(envelope.Message))
			switch envelope.Message.(type) {
			case *actor.Started:
				if parent := getAndClearParentSpan(c); parent != nil {
					ctx = trace.ContextWithSpan(ctx, parent)
				}
			case *actor.Stopping:
				if state.parent != nil {
					if parent := state.parent.get(); parent != nil {
						ctx = trace.ContextWithSpan(ctx, parent)
					}
				}
				var shutdown trace.Span
				ctx, shutdown = otel.Tracer("protoactor/middleware").Start(ctx, fmt.Sprintf("%T/stopping", c.Actor()))
				setSpanAttributes(shutdown, c, envelope)
				state.stopping.set(shutdown)
				// Successful shutdown ends at actor finalization, after children and
				// Stopped delivery, even if another middleware filters Stopped.
				invokeStopping(c, envelope, next, state, ctx)
				return
			case *actor.Stopped:
				if shutdown := state.stopping.get(); shutdown != nil {
					ctx = trace.ContextWithSpan(ctx, shutdown)
				}
			}
			ctx, span := otel.Tracer("protoactor/middleware").Start(ctx, name)
			invokeReceive(c, envelope, next, state, ctx, span)
		}
	}
}

func invokeStopping(c actor.ReceiverContext, envelope *actor.MessageEnvelope, next actor.ReceiverFunc, state *spanState, ctx context.Context) {
	completed := false
	defer func() {
		if !completed {
			state.stopping.end()
		}
	}()
	ctx, span := otel.Tracer("protoactor/middleware").Start(ctx, "stopping-handling")
	invokeReceive(c, envelope, next, state, ctx, span)
	completed = true
}

func invokeReceive(c actor.ReceiverContext, envelope *actor.MessageEnvelope, next actor.ReceiverFunc, state *spanState, ctx context.Context, span trace.Span) {
	previous := state.active
	state.active = span
	defer func() { state.active = previous; span.End() }()
	setSpanAttributes(span, c, envelope)
	inbound := copyEnvelope(envelope)
	otel.GetTextMapPropagator().Inject(ctx, messageEnvelopeCarrier{inbound})
	next(c, inbound)
}

func setSpanAttributes(span trace.Span, ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
	span.SetAttributes(attribute.String("ActorPID", ctx.Self().String()), attribute.String("ActorType", fmt.Sprintf("%T", ctx.Actor())), attribute.String("MessageType", actor.MessageType(envelope.Message)))
}
