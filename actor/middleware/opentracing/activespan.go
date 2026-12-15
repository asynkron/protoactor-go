// Package opentracing integrates OpenTracing with Proto.Actor.
package opentracing

import (
	"fmt"
	"sync"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/opentracing/opentracing-go"
)

var activeSpan = sync.Map{}

func getActiveSpan(pid *actor.PID) opentracing.Span {
	k, ok := keyForPID(pid)
	if !ok {
		return nil
	}
	value, loaded := activeSpan.Load(k)
	if !loaded {
		return nil
	}

	span, _ := value.(opentracing.Span)
	return span
}

func clearActiveSpan(pid *actor.PID) {
	if k, ok := keyForPID(pid); ok {
		activeSpan.Delete(k)
	}
}

func setActiveSpan(pid *actor.PID, span opentracing.Span) {
	if k, ok := keyForPID(pid); ok {
		activeSpan.Store(k, span)
	}
}

// GetActiveSpan returns the span currently associated with the actor context.
// A new span is started if no active span is found.
func GetActiveSpan(context actor.Context) opentracing.Span {
	span := getActiveSpan(context.Self())
	if span == nil {
		// TODO: Fix finding the real span always or handle no-span better on receiving side
		span = opentracing.StartSpan(fmt.Sprintf("%T/%s", context.Actor(), actor.MessageType(context.Message())))
	}

	return span
}
