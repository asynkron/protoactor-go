package opentelemetry

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/ctxext"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestShutdownSpansSurviveFilteredStopped(t *testing.T) {
	for _, filterStopped := range []bool{false, true} {
		name := "normal"
		if filterStopped {
			name = "filtered"
		}
		t.Run(name, func(t *testing.T) {
			recorder := setupInMemoryOTel(t)
			system := actor.NewActorSystem()
			root := actor.NewRootContext(system, nil).WithSpawnMiddleware(TracingMiddleware())
			childStopping := make(chan struct{})
			releaseChild := make(chan struct{})
			var releaseOnce sync.Once
			release := func() { releaseOnce.Do(func() { close(releaseChild) }) }
			t.Cleanup(release)
			childStopped := make(chan struct{})
			filter := func(next actor.ReceiverFunc) actor.ReceiverFunc {
				return func(c actor.ReceiverContext, envelope *actor.MessageEnvelope) {
					if _, stopped := envelope.Message.(*actor.Stopped); stopped && filterStopped {
						return
					}
					next(c, envelope)
				}
			}
			var parentID, childID string
			parent := root.Spawn(actor.PropsFromFunc(func(c actor.Context) {
				if _, ok := c.Message().(string); ok {
					child := c.Spawn(actor.PropsFromFunc(func(c actor.Context) {
						switch c.Message().(type) {
						case *actor.Stopping:
							close(childStopping)
							<-releaseChild
						case *actor.Stopped:
							close(childStopped)
						}
					}, actor.WithReceiverMiddleware(filter)))
					c.Respond(child)
				}
			}, actor.WithReceiverMiddleware(filter)))
			rawChild, err := root.RequestFuture(parent, "spawn", 5*time.Second).Result()
			require.NoError(t, err)
			parentID, childID = parent.String(), rawChild.(*actor.PID).String()
			done := root.StopFuture(parent)
			select {
			case <-childStopping:
			case <-time.After(5 * time.Second):
				t.Fatal("child did not enter shutdown")
			}
			// The parent shutdown must remain open throughout child termination.
			for _, span := range recorder.Ended() {
				require.False(t, strings.HasSuffix(span.Name(), "/stopping"), "shutdown ended while child is still running")
			}
			root.Stop(parent)
			root.Stop(rawChild.(*actor.PID))
			release()
			require.NoError(t, done.Wait())
			parentStop := shutdownSpanFor(t, recorder, parentID)
			childStop := shutdownSpanFor(t, recorder, childID)
			require.Equal(t, parentStop.SpanContext().TraceID(), childStop.SpanContext().TraceID())
			require.Equal(t, parentStop.SpanContext().SpanID(), childStop.Parent().SpanID())
			require.False(t, parentStop.EndTime().Before(childStop.EndTime()))
			stoppedDelivered := false
			select {
			case <-childStopped:
				stoppedDelivered = true
			default:
			}
			require.Equal(t, !filterStopped, stoppedDelivered)
			assertSpansFinished(t, recorder)
		})
	}
}

func shutdownSpanFor(t *testing.T, recorder *tracetest.SpanRecorder, pid string) sdktrace.ReadOnlySpan {
	t.Helper()
	for _, span := range recorder.Ended() {
		if !strings.HasSuffix(span.Name(), "/stopping") {
			continue
		}
		for _, attribute := range span.Attributes() {
			if attribute.Key == "ActorPID" && attribute.Value.AsString() == pid {
				return span
			}
		}
	}
	t.Fatalf("no shutdown span for %s", pid)
	return nil
}

// Supplies context storage only; the production receiver owns the lifecycle.
type lifecycleContext struct {
	actor.ReceiverContext
	extensions *ctxext.ContextExtensions
}

func (c lifecycleContext) Self() *actor.PID   { return actor.NewPID("nonhost", "panic") }
func (c lifecycleContext) Actor() actor.Actor { return actor.ReceiveFunc(func(actor.Context) {}) }
func (c lifecycleContext) Get(id ctxext.ContextExtensionID) ctxext.ContextExtension {
	return c.extensions.Get(id)
}
func (c lifecycleContext) Set(extension ctxext.ContextExtension) { c.extensions.Set(extension) }

func TestShutdownHandlerPanicFinishesSpans(t *testing.T) {
	for _, stage := range []string{"stopping", "stopped"} {
		t.Run(stage, func(t *testing.T) {
			recorder := setupInMemoryOTel(t)
			ctx := lifecycleContext{extensions: ctxext.NewContextExtensions()}
			var message interface{} = &actor.Stopping{}
			if stage == "stopped" {
				ReceiverMiddleware()(func(actor.ReceiverContext, *actor.MessageEnvelope) {})(ctx, actor.WrapEnvelope(message))
				message = &actor.Stopped{}
			}
			receive := ReceiverMiddleware()(func(actor.ReceiverContext, *actor.MessageEnvelope) { panic("shutdown failed") })
			require.PanicsWithValue(t, "shutdown failed", func() { receive(ctx, actor.WrapEnvelope(message)) })
			if stage == "stopping" {
				assertSpansFinished(t, recorder)
			}
			ctx.extensions.Finalize()
			assertSpansFinished(t, recorder)
			// Repeated cleanup must not produce another completed span.
			ctx.extensions.Finalize()
			assertSpansFinished(t, recorder)
		})
	}
}

func TestReceivePanicClearsSpanBeforeRestart(t *testing.T) {
	recorder := setupInMemoryOTel(t)
	system := actor.NewActorSystem()
	root := actor.NewRootContext(system, nil).WithSpawnMiddleware(TracingMiddleware())
	observed := make(chan trace.SpanContext, 2)
	var crashed trace.SpanContext
	pid := root.Spawn(actor.PropsFromFunc(func(c actor.Context) {
		switch c.Message() {
		case "crash":
			crashed = GetActiveSpan(c).SpanContext()
			panic("handling failed")
		case "check":
			observed <- GetActiveSpan(c).SpanContext()
			c.Respond("recovered")
		}
	}))
	root.Send(pid, "crash")
	result, err := root.RequestFuture(pid, "check", 5*time.Second).Result()
	require.NoError(t, err)
	require.Equal(t, "recovered", result)
	require.NotEqual(t, crashed.SpanID(), (<-observed).SpanID())
	require.NoError(t, root.StopFuture(pid).Wait())
	assertSpansFinished(t, recorder)
}
