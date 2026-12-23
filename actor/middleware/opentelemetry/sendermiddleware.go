package opentelemetry

import (
	"context"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel"
)

// SenderMiddleware propagates the configured OpenTelemetry context from
// MessageHeader into an isolated outbound envelope. Other context headers stay local.
func SenderMiddleware() actor.SenderMiddleware {
	return func(next actor.SenderFunc) actor.SenderFunc {
		return func(ctx actor.SenderContext, target *actor.PID, envelope *actor.MessageEnvelope) {
			propagator := otel.GetTextMapPropagator()
			parent := propagator.Extract(context.Background(), messageHeaderCarrier{ctx.MessageHeader()})
			outbound := copyEnvelope(envelope)
			propagator.Inject(parent, messageEnvelopeCarrier{outbound})
			next(ctx, target, outbound)
		}
	}
}
