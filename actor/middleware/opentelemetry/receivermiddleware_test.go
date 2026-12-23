package opentelemetry

import (
	"io"
	"log/slog"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

// Only supply context data; the real middleware owns span creation and cleanup.
type lifecycleContext struct {
	actor.ReceiverContext
	pid    *actor.PID
	logger *slog.Logger
}

func (c lifecycleContext) Self() *actor.PID     { return c.pid }
func (c lifecycleContext) Parent() *actor.PID   { return nil }
func (c lifecycleContext) Actor() actor.Actor   { return actor.ReceiveFunc(func(actor.Context) {}) }
func (c lifecycleContext) Logger() *slog.Logger { return c.logger }

func TestReceiverMiddleware_SpanLifecycle(t *testing.T) {
	for _, stage := range []string{"message", "stopping", "stopped"} {
		for _, panics := range []bool{false, true} {
			name := stage + "/normal"
			if panics {
				name = stage + "/panic"
			}
			t.Run(name, func(t *testing.T) {
				exporter := setupInMemoryOTel(t)
				ctx := lifecycleContext{
					pid:    actor.NewPID("nonhost", name),
					logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
				}
				var observed trace.Span
				var message interface{} = "work"
				if stage == "stopping" {
					message = &actor.Stopping{}
				}
				if stage == "stopped" {
					ReceiverMiddleware()(func(actor.ReceiverContext, *actor.MessageEnvelope) {})(ctx, actor.WrapEnvelope(&actor.Stopping{}))
					observed = getStoppingSpan(ctx.pid)
					message = &actor.Stopped{}
				}
				called := false
				envelope := actor.WrapEnvelope(message)
				receive := ReceiverMiddleware()(func(c actor.ReceiverContext, env *actor.MessageEnvelope) {
					called = true
					require.Same(t, envelope, env, "middleware must preserve the message envelope")
					if stage == "message" {
						observed = getActiveSpan(c.Self())
					} else if stage == "stopping" {
						observed = getStoppingSpan(c.Self())
					}
					require.NotNil(t, observed, "the handler must actually run with a span")
					if panics {
						panic("handler failure")
					}
				})
				if panics {
					require.PanicsWithValue(t, "handler failure", func() { receive(ctx, envelope) })
				} else {
					receive(ctx, envelope)
				}
				require.True(t, called)
				if stage == "stopping" && !panics {
					// Normal stopping spans intentionally live until Stopped.
					require.Same(t, observed, getStoppingSpan(ctx.pid))
					ReceiverMiddleware()(func(actor.ReceiverContext, *actor.MessageEnvelope) {})(ctx, actor.WrapEnvelope(&actor.Stopped{}))
				}
				require.Nil(t, getActiveSpan(ctx.pid))
				require.Nil(t, getStoppingSpan(ctx.pid))
				finished := false
				handlingFinished := stage == "message"
				for _, span := range exporter.GetSpans() {
					if span.SpanContext.SpanID() == observed.SpanContext().SpanID() {
						finished = true
						require.False(t, span.EndTime.IsZero())
					}
					if span.Name == "stopping-handling" {
						handlingFinished = true
						require.Equal(t, observed.SpanContext().SpanID(), span.Parent.SpanID())
					}
				}
				require.True(t, finished, "the observed handler span must be exported")
				require.True(t, handlingFinished, "the stopping handler span must finish even on panic")
			})
		}
	}
}
