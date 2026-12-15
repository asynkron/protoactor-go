package opentracing

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/opentracing/opentracing-go"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func syncMapLen(m *sync.Map) int {
	count := 0
	m.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

func setupMockTracer(t *testing.T) *mocktracer.MockTracer {
	t.Helper()
	prev := opentracing.GlobalTracer()
	mt := mocktracer.New()
	opentracing.SetGlobalTracer(mt)
	t.Cleanup(func() {
		opentracing.SetGlobalTracer(prev)
	})
	return mt
}

func TestTracingMiddleware_SharedPropsAndParentSpanLinking(t *testing.T) {
	mt := setupMockTracer(t)

	system := actor.NewActorSystem()
	root := actor.NewRootContext(system, nil).WithSpawnMiddleware(TracingMiddleware())

	var startedCount atomic.Int32
	parentSpanIDCh := make(chan int, 1)

	childProps := actor.PropsFromFunc(func(c actor.Context) {
		switch c.Message().(type) {
		case *actor.Started:
			startedCount.Add(1)
		case string:
			c.Respond("pong")
		}
	})

	parentProps := actor.PropsFromFunc(func(c actor.Context) {
		if n, ok := c.Message().(int); ok {
			if s, ok := getActiveSpan(c.Self()).(*mocktracer.MockSpan); ok && s != nil {
				parentSpanIDCh <- s.SpanContext.SpanID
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

	parentSpanID := <-parentSpanIDCh
	require.NotZero(t, parentSpanID)

	linkedChildren := 0
	for _, s := range mt.FinishedSpans() {
		if s.ParentID == parentSpanID {
			linkedChildren++
		}
	}
	assert.GreaterOrEqual(t, linkedChildren, 20, "all spawned children must link to the parent span")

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
	setupMockTracer(t)

	sys1 := actor.NewActorSystem()
	sys2 := actor.NewActorSystem()
	root1 := actor.NewRootContext(sys1, nil).WithSpawnMiddleware(TracingMiddleware())
	root2 := actor.NewRootContext(sys2, nil).WithSpawnMiddleware(TracingMiddleware())

	gate := make(chan struct{})
	entered := make(chan struct{}, 2)
	spanIDs := make(chan int, 2)

	props := actor.PropsFromFunc(func(c actor.Context) {
		if _, ok := c.Message().(string); ok {
			before, _ := getActiveSpan(c.Self()).(*mocktracer.MockSpan)
			entered <- struct{}{}
			<-gate
			after, _ := getActiveSpan(c.Self()).(*mocktracer.MockSpan)
			if before != nil && after != nil && before.SpanContext.SpanID == after.SpanContext.SpanID {
				spanIDs <- after.SpanContext.SpanID
			}
			c.Respond("ok")
		}
	})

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

	require.Equal(t, 2, len(spanIDs))
	id1 := <-spanIDs
	id2 := <-spanIDs
	assert.NotEqual(t, id1, id2)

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
