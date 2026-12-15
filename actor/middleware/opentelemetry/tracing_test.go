package opentelemetry

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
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

func TestTracingMiddleware_SharedPropsAndNoSpanLeaks(t *testing.T) {
	system := actor.NewActorSystem()
	root := actor.NewRootContext(system, nil).WithSpawnMiddleware(TracingMiddleware())

	var startedCount atomic.Int32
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
			for i := 0; i < n; i++ {
				child := c.Spawn(childProps)
				res, err := c.RequestFuture(child, "ping", time.Second).Result()
				require.NoError(t, err)
				require.Equal(t, "pong", res)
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
