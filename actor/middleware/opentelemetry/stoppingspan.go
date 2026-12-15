package opentelemetry

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/trace"
)

var stoppingSpans = sync.Map{}

func getAndClearStoppingSpan(pid *actor.PID) trace.Span {
	if pid == nil {
		return nil
	}
	value, loaded := stoppingSpans.LoadAndDelete(pid)
	if !loaded {
		return nil
	}
	span, _ := value.(trace.Span)
	return span
}

func getStoppingSpan(pid *actor.PID) trace.Span {
	if pid == nil {
		return nil
	}
	value, loaded := stoppingSpans.Load(pid)
	if !loaded {
		return nil
	}
	span, _ := value.(trace.Span)
	return span
}

func setStoppingSpan(pid *actor.PID, span trace.Span) {
	if pid == nil {
		return
	}
	if prev, loaded := stoppingSpans.Swap(pid, span); loaded {
		if prevSpan, ok := prev.(trace.Span); ok && prevSpan != nil {
			prevSpan.End()
		}
	}
}
