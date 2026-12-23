package opentelemetry

import (
	"context"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type propagationWork struct{ observations chan propagationObservation }
type propagationObservation struct {
	span    trace.SpanContext
	headers map[string]string
	sender  *actor.PID
}

func TestRootTracePropagation(t *testing.T) {
	for _, mode := range []string{"Request", "RequestFuture"} {
		for _, traceparent := range []string{"00-0123456789abcdef0123456789abcdef-0123456789abcdef-01", "", "invalid"} {
			t.Run(mode+"/"+traceparent, func(t *testing.T) {
				recorder := setupInMemoryOTel(t)
				otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
				system := actor.NewActorSystem()
				headers := map[string]string{"traceparent": traceparent, "baggage": "tenant=example", "local": "root-only"}
				root := actor.NewRootContext(system, nil).WithHeaders(headers).
					WithSenderMiddleware(SenderMiddleware()).WithSpawnMiddleware(TracingMiddleware())
				observations := make(chan propagationObservation, 4)
				outbound := actor.WrapEnvelope(&propagationWork{observations: observations})
				outbound.SetHeader("outgoing", "preserved")
				outbound.Sender = actor.NewPID("nonhost", "caller-sender")
				bProps := actor.PropsFromFunc(func(c actor.Context) {
					if work, ok := c.Message().(*propagationWork); ok {
						work.observations <- propagationObservation{GetActiveSpan(c).SpanContext(), c.MessageHeader().ToMap(), c.Sender()}
					}
				})
				input := actor.WrapEnvelope(&propagationWork{observations: observations})
				input.SetHeader("input", "preserved")
				for i := 0; i < 2; i++ {
					b := root.Spawn(bProps)
					a := root.Spawn(actor.PropsFromFunc(func(c actor.Context) {
						if work, ok := c.Message().(*propagationWork); ok {
							work.observations <- propagationObservation{GetActiveSpan(c).SpanContext(), c.MessageHeader().ToMap(), c.Sender()}
							c.Send(b, outbound)
							if c.Sender() != nil {
								c.Respond("accepted")
							}
						}
					}))
					if mode == "Request" {
						root.Request(a, input)
					} else {
						result, err := root.RequestFuture(a, input.Message, 5*time.Second).Result()
						require.NoError(t, err)
						require.Equal(t, "accepted", result)
					}
					first := receiveObservation(t, observations)
					second := receiveObservation(t, observations)
					require.Equal(t, first.span.TraceID(), second.span.TraceID())
					require.NotEqual(t, first.span.SpanID(), second.span.SpanID())
					require.Empty(t, first.headers["local"])
					require.Empty(t, second.headers["local"])
					require.Equal(t, "tenant=example", second.headers["baggage"])
					require.Equal(t, "preserved", second.headers["outgoing"])
					require.Equal(t, outbound.Sender, second.sender)
					if mode == "Request" {
						require.Equal(t, "preserved", first.headers["input"])
					}
					// Drain all receive work before inspecting recorded parent IDs.
					require.NoError(t, root.StopFuture(a).Wait())
					require.NoError(t, root.StopFuture(b).Wait())
					var aParent, bParent trace.SpanContext
					for _, span := range recorder.Ended() {
						if span.SpanContext().SpanID() == first.span.SpanID() {
							aParent = span.Parent()
						}
						if span.SpanContext().SpanID() == second.span.SpanID() {
							bParent = span.Parent()
						}
					}
					external := trace.SpanContextFromContext(propagation.TraceContext{}.Extract(context.Background(), propagation.MapCarrier(headers)))
					require.Equal(t, external.IsValid(), aParent.IsValid())
					if external.IsValid() {
						require.Equal(t, external.TraceID(), first.span.TraceID())
						require.Equal(t, external.SpanID(), aParent.SpanID())
					}
					require.Equal(t, first.span.SpanID(), bParent.SpanID())
					require.Equal(t, map[string]string{"outgoing": "preserved"}, outbound.Header.ToMap())
					require.Equal(t, map[string]string{"input": "preserved"}, input.Header.ToMap())
					require.Equal(t, traceparent, headers["traceparent"])
					assertSpansFinished(t, recorder)
				}
			})
		}
	}
}

func receiveObservation(t *testing.T, observations <-chan propagationObservation) propagationObservation {
	t.Helper()
	select {
	case observation := <-observations:
		return observation
	case <-time.After(5 * time.Second):
		t.Fatal("actor did not report trace context")
		return propagationObservation{}
	}
}

func TestReceiverPreservesCallerEnvelope(t *testing.T) {
	recorder := setupInMemoryOTel(t)
	system := actor.NewActorSystem()
	root := actor.NewRootContext(system, nil).WithHeaders(map[string]string{"local": "root-only"}).WithSpawnMiddleware(TracingMiddleware())
	observations := make(chan propagationObservation, 2)
	pid := root.Spawn(actor.PropsFromFunc(func(c actor.Context) {
		if _, ok := c.Message().(string); ok {
			observations <- propagationObservation{GetActiveSpan(c).SpanContext(), c.MessageHeader().ToMap(), c.Sender()}
		}
	}))
	envelope := actor.WrapEnvelope("work")
	envelope.SetHeader("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	envelope.SetHeader("metadata", "preserved")
	original := envelope.Header.ToMap()
	root.Request(pid, envelope)
	first := receiveObservation(t, observations)
	root.Request(pid, envelope)
	second := receiveObservation(t, observations)
	require.NoError(t, root.StopFuture(pid).Wait())
	require.Equal(t, original, envelope.Header.ToMap())
	require.NotEqual(t, first.span.SpanID(), second.span.SpanID())
	require.NotEqual(t, original["traceparent"], first.headers["traceparent"])
	require.Equal(t, "preserved", first.headers["metadata"])
	require.Empty(t, first.headers["local"])
	assertSpansFinished(t, recorder)
}
