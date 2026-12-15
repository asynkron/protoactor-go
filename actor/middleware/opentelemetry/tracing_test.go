package opentelemetry

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func syncMapLen(m *sync.Map) int {
	count := 0
	m.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

func setupInMemoryOTel(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()

	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(t.Context())
	})
	return exporter
}

func TestTracingMiddleware_SharedPropsAndParentSpanLinking(t *testing.T) {
	exporter := setupInMemoryOTel(t)

	system := actor.NewActorSystem()
	root := actor.NewRootContext(system, nil).WithSpawnMiddleware(TracingMiddleware())

	var startedCount atomic.Int32
	childStartContexts := make(chan trace.SpanContext, 25)
	parentSpawnSpanID := make(chan trace.SpanContext, 1)

	childProps := actor.PropsFromFunc(func(c actor.Context) {
		switch c.Message().(type) {
		case *actor.Started:
			startedCount.Add(1)
			if s := getActiveSpan(c.Self()); s != nil {
				childStartContexts <- s.SpanContext()
			}
		case string:
			c.Respond("pong")
		}
	})

	parentProps := actor.PropsFromFunc(func(c actor.Context) {
		if n, ok := c.Message().(int); ok {
			if s := getActiveSpan(c.Self()); s != nil {
				parentSpawnSpanID <- s.SpanContext()
			}
			for i := 0; i < n; i++ {
				child := c.Spawn(childProps)
				res, err := c.RequestFuture(child, "ping", time.Second).Result()
				if err != nil {
					c.Respond(err)
					return
				}
				if res != "pong" {
					c.Respond("unexpected response")
					return
				}
				_ = c.StopFuture(child).Wait()
			}
			c.Respond("done")
		}
	})

	parent := root.Spawn(parentProps)
	res, err := root.RequestFuture(parent, 20, 5*time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, "done", res)
	assert.Equal(t, int32(20), startedCount.Load())

	_ = root.StopFuture(parent).Wait()

	// Verify parent -> child span linking via exported spans.
	parentSC := <-parentSpawnSpanID
	require.True(t, parentSC.IsValid())

	spans := exporter.GetSpans()
	require.NotEmpty(t, spans)

	linkedChildren := 0
	for _, s := range spans {
		if s.Parent.SpanID() == parentSC.SpanID() && s.SpanContext.TraceID() == parentSC.TraceID() {
			linkedChildren++
		}
	}
	assert.GreaterOrEqual(t, linkedChildren, 20, "all spawned children must link their Started/message spans to the parent span")
	assert.Equal(t, 20, len(childStartContexts))

	// Also verify panic during *actor.Stopping does not leak stoppingSpans.
	panicOnStop := root.Spawn(actor.PropsFromFunc(func(c actor.Context) {
		if _, ok := c.Message().(*actor.Stopping); ok {
			panic("boom during stopping")
		}
	}))
	system.Root.Stop(panicOnStop)

	require.Eventually(t, func() bool {
		return syncMapLen(&activeSpan) == 0 && syncMapLen(&stoppingSpans) == 0
	}, 2*time.Second, 10*time.Millisecond)
}

func TestTracingMiddleware_MultiActorSystemIsolationAndRestart(t *testing.T) {
	setupInMemoryOTel(t)

	sys1 := actor.NewActorSystem()
	sys2 := actor.NewActorSystem()
	root1 := actor.NewRootContext(sys1, nil).WithSpawnMiddleware(TracingMiddleware())
	root2 := actor.NewRootContext(sys2, nil).WithSpawnMiddleware(TracingMiddleware())

	gate := make(chan struct{})
	entered := make(chan struct{}, 2)
	spanCh := make(chan trace.SpanContext, 2)

	props := actor.PropsFromFunc(func(c actor.Context) {
		if _, ok := c.Message().(string); ok {
			s := getActiveSpan(c.Self())
			entered <- struct{}{}
			<-gate
			// After concurrent execution in both ActorSystems with identical Address/Id,
			// each actor must still observe its own active span.
			after := getActiveSpan(c.Self())
			if s != nil && after != nil && s.SpanContext().SpanID() == after.SpanContext().SpanID() {
				spanCh <- after.SpanContext()
			}
			c.Respond("ok")
		}
	})

	// Both systems assign the same Address ("nonhost") and Id ("$1").
	p1 := root1.Spawn(props)
	p2 := root2.Spawn(props)
	require.Equal(t, p1.Address, p2.Address)
	require.Equal(t, p1.Id, p2.Id)

	f1 := root1.RequestFuture(p1, "work", 2*time.Second)
	f2 := root2.RequestFuture(p2, "work", 2*time.Second)
	<-entered
	<-entered
	close(gate)

	_, err := f1.Result()
	require.NoError(t, err)
	_, err = f2.Result()
	require.NoError(t, err)

	require.Equal(t, 2, len(spanCh))
	sc1 := <-spanCh
	sc2 := <-spanCh
	assert.NotEqual(t, sc1.SpanID(), sc2.SpanID())

	_ = root1.StopFuture(p1).Wait()
	_ = root2.StopFuture(p2).Wait()

	// Verify actor restart does not leak spans or panic.
	var panickedOnce atomic.Bool
	restarted := root1.Spawn(actor.PropsFromFunc(func(c actor.Context) {
		if msg, ok := c.Message().(string); ok {
			if msg == "crash" && panickedOnce.CompareAndSwap(false, true) {
				panic("transient failure")
			}
			c.Respond("recovered")
		}
	}))
	root1.Send(restarted, "crash")
	res, err := root1.RequestFuture(restarted, "check", 2*time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, "recovered", res)
	_ = root1.StopFuture(restarted).Wait()

	require.Eventually(t, func() bool {
		return syncMapLen(&activeSpan) == 0 && syncMapLen(&stoppingSpans) == 0
	}, 2*time.Second, 10*time.Millisecond)
}
