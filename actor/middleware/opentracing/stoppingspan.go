package opentracing

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/opentracing/opentracing-go"
)

type pidKey struct {
	address string
	id      string
}

func keyForPID(pid *actor.PID) (pidKey, bool) {
	if pid == nil {
		return pidKey{}, false
	}
	return pidKey{address: pid.Address, id: pid.Id}, true
}

var stoppingSpans = sync.Map{}

func getAndClearStoppingSpan(pid *actor.PID) opentracing.Span {
	k, ok := keyForPID(pid)
	if !ok {
		return nil
	}
	value, loaded := stoppingSpans.LoadAndDelete(k)
	if !loaded {
		return nil
	}
	span, _ := value.(opentracing.Span)
	return span
}

func getStoppingSpan(pid *actor.PID) opentracing.Span {
	k, ok := keyForPID(pid)
	if !ok {
		return nil
	}
	value, loaded := stoppingSpans.Load(k)
	if !loaded {
		return nil
	}
	span, _ := value.(opentracing.Span)
	return span
}

func setStoppingSpan(pid *actor.PID, span opentracing.Span) {
	k, ok := keyForPID(pid)
	if !ok {
		return
	}
	if prev, loaded := stoppingSpans.Swap(k, span); loaded {
		if prevSpan, ok := prev.(opentracing.Span); ok && prevSpan != nil {
			prevSpan.Finish()
		}
	}
}
