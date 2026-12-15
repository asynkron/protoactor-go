package opentracing

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/opentracing/opentracing-go"
)

var stoppingSpans = sync.Map{}

func getAndClearStoppingSpan(pid *actor.PID) opentracing.Span {
	if pid == nil {
		return nil
	}
	value, loaded := stoppingSpans.LoadAndDelete(pid)
	if !loaded {
		return nil
	}
	span, _ := value.(opentracing.Span)
	return span
}

func getStoppingSpan(pid *actor.PID) opentracing.Span {
	if pid == nil {
		return nil
	}
	value, loaded := stoppingSpans.Load(pid)
	if !loaded {
		return nil
	}
	span, _ := value.(opentracing.Span)
	return span
}

func setStoppingSpan(pid *actor.PID, span opentracing.Span) {
	if pid == nil {
		return
	}
	if prev, loaded := stoppingSpans.Swap(pid, span); loaded {
		if prevSpan, ok := prev.(opentracing.Span); ok && prevSpan != nil {
			prevSpan.Finish()
		}
	}
}
