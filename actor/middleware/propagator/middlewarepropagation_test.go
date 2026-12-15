package propagator

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
)

func TestPropagator(t *testing.T) {
	mutex := &sync.Mutex{}
	spawningCounter := 0
	system := actor.NewActorSystem()

	propagator := New().
		WithItselfForwarded().
		WithSpawnMiddleware(func(next actor.SpawnFunc) actor.SpawnFunc {
			return func(actorSystem *actor.ActorSystem, id string, props *actor.Props, parentContext actor.SpawnerContext) (pid *actor.PID, e error) {
				mutex.Lock()
				spawningCounter++
				mutex.Unlock()
				return next(actorSystem, id, props, parentContext)
			}
		})

	var start func(input int) *actor.Props
	start = func(input int) *actor.Props {
		return actor.PropsFromFunc(func(c actor.Context) {
			switch c.Message().(type) {
			case *actor.Started:
				if input > 0 {
					c.Spawn(start(input - 1))
				}
			}
		})
	}

	rootContext := actor.NewRootContext(system, nil).WithSpawnMiddleware(propagator.SpawnMiddleware)
	root := rootContext.Spawn(start(5))

	_ = rootContext.StopFuture(root).Wait()

	assert.Equal(t, spawningCounter, 5)
}

func TestPropagator_SharedPropsDoesNotAmplify(t *testing.T) {
	var spawnCalls atomic.Int32
	var receiveCalls atomic.Int32
	system := actor.NewActorSystem()

	p := New().
		WithItselfForwarded().
		WithSpawnMiddleware(func(next actor.SpawnFunc) actor.SpawnFunc {
			return func(actorSystem *actor.ActorSystem, id string, props *actor.Props, parentContext actor.SpawnerContext) (*actor.PID, error) {
				spawnCalls.Add(1)
				return next(actorSystem, id, props, parentContext)
			}
		}).
		WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
			return func(c actor.ReceiverContext, env *actor.MessageEnvelope) {
				if _, ok := env.Message.(string); ok {
					receiveCalls.Add(1)
				}
				next(c, env)
			}
		})

	rootContext := actor.NewRootContext(system, nil).WithSpawnMiddleware(p.SpawnMiddleware)

	// Reuse the exact same *actor.Props across many child spawns from a traced parent.
	sharedChildProps := actor.PropsFromFunc(func(c actor.Context) {
		if _, ok := c.Message().(string); ok {
			c.Respond("ok")
		}
	})

	const numSpawns = 25
	parentProps := actor.PropsFromFunc(func(c actor.Context) {
		if n, ok := c.Message().(int); ok {
			for i := 0; i < n; i++ {
				child := c.Spawn(sharedChildProps)
				res, err := c.RequestFuture(child, "ping", time.Second).Result()
				assert.NoError(t, err)
				assert.Equal(t, "ok", res)
				_ = c.StopFuture(child).Wait()
			}
			c.Respond("done")
		}
	})

	parent := rootContext.Spawn(parentProps)
	res, err := rootContext.RequestFuture(parent, numSpawns, 5*time.Second).Result()
	assert.NoError(t, err)
	assert.Equal(t, "done", res)
	_ = rootContext.StopFuture(parent).Wait()

	// Without cloning Props, spawnCalls would grow exponentially (2^25) and receiveCalls quadratically.
	assert.Equal(t, int32(numSpawns), spawnCalls.Load())
	assert.Equal(t, int32(numSpawns), receiveCalls.Load())

	// Verify sharedChildProps was not mutated by propagation: spawning it directly must not trigger propagated middleware.
	plainChild := system.Root.Spawn(sharedChildProps)
	res, err = system.Root.RequestFuture(plainChild, "ping", time.Second).Result()
	assert.NoError(t, err)
	assert.Equal(t, "ok", res)
	_ = system.Root.StopFuture(plainChild).Wait()
	assert.Equal(t, int32(numSpawns), receiveCalls.Load())
}

func TestPropagator_EmptyFastPath(t *testing.T) {
	system := actor.NewActorSystem()
	root := actor.NewRootContext(system, nil).WithSpawnMiddleware(New().SpawnMiddleware)
	pid := root.Spawn(actor.PropsFromFunc(func(c actor.Context) {
		if _, ok := c.Message().(string); ok {
			c.Respond("ok")
		}
	}))
	defer func() { _ = root.StopFuture(pid).Wait() }()

	res, err := root.RequestFuture(pid, "ping", time.Second).Result()
	assert.NoError(t, err)
	assert.Equal(t, "ok", res)
}
