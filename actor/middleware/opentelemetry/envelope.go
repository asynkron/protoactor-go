package opentelemetry

import (
	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/propagation"
)

type messageEnvelopeCarrier struct {
	envelope *actor.MessageEnvelope
}

func (c messageEnvelopeCarrier) Get(key string) string {
	if c.envelope == nil || c.envelope.Header == nil {
		return ""
	}
	return c.envelope.Header.Get(key)
}

func (c messageEnvelopeCarrier) Set(key, val string) {
	if c.envelope != nil {
		c.envelope.SetHeader(key, val)
	}
}

func (c messageEnvelopeCarrier) Keys() []string {
	if c.envelope == nil || c.envelope.Header == nil {
		return nil
	}
	return c.envelope.Header.Keys()
}

var _ propagation.TextMapCarrier = (*messageEnvelopeCarrier)(nil)

type messageHeaderCarrier struct{ actor.ReadonlyMessageHeader }

func (c messageHeaderCarrier) Get(key string) string {
	if c.ReadonlyMessageHeader == nil {
		return ""
	}
	return c.ReadonlyMessageHeader.Get(key)
}

func (c messageHeaderCarrier) Keys() []string {
	if c.ReadonlyMessageHeader == nil {
		return nil
	}
	return c.ReadonlyMessageHeader.Keys()
}

func (messageHeaderCarrier) Set(string, string) {}

func copyEnvelope(envelope *actor.MessageEnvelope) *actor.MessageEnvelope {
	cloned := *envelope
	cloned.Header = make(map[string]string, len(envelope.Header))
	for key, value := range envelope.Header {
		cloned.Header[key] = value
	}
	return &cloned
}
