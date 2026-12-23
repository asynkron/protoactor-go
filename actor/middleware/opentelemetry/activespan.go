// Package opentelemetry provides OpenTelemetry tracing middleware for actors.
package opentelemetry

import (
	"context"
	"fmt"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/ctxext"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

var spanStateExtID = ctxext.NextContextExtensionID()

// Only the owning actor accesses active and parent. Children share stopping,
// whose access is synchronized independently of the context extension store.
type spanState struct {
	active   trace.Span
	parent   *shutdownSpan
	stopping shutdownSpan
}

// ExtensionID identifies actor-local tracing state.
func (*spanState) ExtensionID() ctxext.ContextExtensionID { return spanStateExtID }

// Finalize releases tracing state after the actor's final lifecycle delivery.
func (s *spanState) Finalize() {
	s.active = nil
	s.parent = nil
	s.stopping.end()
}

func getSpanState(ctx actor.ExtensionContext) *spanState {
	if ctx == nil {
		return nil
	}
	state, _ := ctx.Get(spanStateExtID).(*spanState)
	return state
}

func ensureSpanState(ctx actor.ExtensionContext) *spanState {
	state := getSpanState(ctx)
	if state == nil {
		state = &spanState{}
		ctx.Set(state)
	}
	return state
}

func getActiveSpan(ctx actor.ExtensionContext) trace.Span {
	if state := getSpanState(ctx); state != nil {
		return state.active
	}
	return nil
}

// GetActiveSpan exposes the active span for a given actor.Context.
// If no span is present a new span is started to avoid returning nil.
// The caller must end a fallback span; an existing active span is middleware-owned.
// Access the context only from its owning actor's execution.
func GetActiveSpan(ctx actor.Context) trace.Span {
	if span := getActiveSpan(ctx); span != nil {
		return span
	}
	_, span := otel.Tracer("protoactor/middleware").Start(context.Background(), fmt.Sprintf("%T/%s", ctx.Actor(), actor.MessageType(ctx.Message())))
	return span
}
