package opentracing

import (
	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/ctxext"
	"github.com/opentracing/opentracing-go"
)

var parentSpanExtID = ctxext.NextContextExtensionID()

type parentSpanExt struct {
	span opentracing.Span
}

func (*parentSpanExt) ExtensionID() ctxext.ContextExtensionID {
	return parentSpanExtID
}

func getAndClearParentSpan(ctx actor.ExtensionContext) opentracing.Span {
	if ctx == nil {
		return nil
	}
	ext, ok := ctx.Get(parentSpanExtID).(*parentSpanExt)
	if !ok || ext == nil {
		return nil
	}
	span := ext.span
	ext.span = nil
	return span
}
