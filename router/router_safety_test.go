package router

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testHashMessage struct {
	key string
}

func (m testHashMessage) Hash() string {
	return m.key
}

func TestRouters_EmptyRouteesDoNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	routers := []*actor.PID{
		sys.Root.Spawn(NewRoundRobinGroup()),
		sys.Root.Spawn(NewRandomGroup()),
		sys.Root.Spawn(NewBroadcastGroup()),
		sys.Root.Spawn(NewConsistentHashGroup()),
	}

	for _, r := range routers {
		r := r
		defer func() { _ = sys.Root.StopFuture(r).Wait() }()
		assert.NotPanics(t, func() {
			sys.Root.Send(r, "hello")
			sys.Root.Send(r, testHashMessage{key: "k1"})
		})
	}
}

func TestRouter_NilWatchAndNilManagementMessagesDoNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	worker := sys.Root.Spawn(actor.PropsFromFunc(func(actor.Context) {}))
	defer func() { _ = sys.Root.StopFuture(worker).Wait() }()

	r := sys.Root.Spawn(NewRoundRobinGroup(worker))
	defer func() { _ = sys.Root.StopFuture(r).Wait() }()

	proc, ok := sys.ProcessRegistry.Get(r)
	require.True(t, ok)

	assert.NotPanics(t, func() {
		proc.SendSystemMessage(r, &actor.Watch{Watcher: nil})
		proc.SendSystemMessage(r, &actor.Unwatch{Watcher: nil})
		sys.Root.Send(r, &AddRoutee{PID: nil})
		sys.Root.Send(r, &RemoveRoutee{PID: nil})
	})

	res, err := sys.Root.RequestFuture(r, &GetRoutees{}, time.Second).Result()
	require.NoError(t, err)
	routees, ok := res.(*Routees)
	require.True(t, ok)
	assert.Len(t, routees.PIDs, 1)
}

func TestBroadcastRouter_ClonesMessageEnvelopeHeaders(t *testing.T) {
	sys := actor.NewActorSystem()
	var received atomic.Int32
	done := make(chan struct{}, 2)
	var mu sync.Mutex
	seenEnvs := make([]*actor.MessageEnvelope, 0, 2)

	props := NewBroadcastPool(
		2,
		actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
			return func(ctx actor.ReceiverContext, env *actor.MessageEnvelope) {
				if _, ok := env.Message.(string); ok {
					// Mutate the actual delivered envelope headers concurrently across routees.
					env.SetHeader("worker", ctx.Self().Id)
					mu.Lock()
					seenEnvs = append(seenEnvs, env)
					mu.Unlock()
				}
				next(ctx, env)
			}
		}),
		actor.WithFunc(func(ctx actor.Context) {
			if _, ok := ctx.Message().(string); ok {
				received.Add(1)
				done <- struct{}{}
			}
		}),
	)

	r := sys.Root.Spawn(props)
	defer func() { _ = sys.Root.StopFuture(r).Wait() }()

	env := &actor.MessageEnvelope{
		Header:  map[string]string{"trace": "abc"},
		Message: "ping",
	}
	sys.Root.Send(r, env)

	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for broadcast routees")
		}
	}
	assert.Equal(t, int32(2), received.Load())
	assert.Len(t, seenEnvs, 2)
	assert.NotSame(t, env, seenEnvs[0])
	assert.NotSame(t, env, seenEnvs[1])
	assert.NotSame(t, seenEnvs[0], seenEnvs[1])
	assert.Equal(t, "abc", env.Header.Get("trace"))
	assert.Equal(t, "", env.Header.Get("worker"))
}

func TestRouter_DoesNotReRunRootSenderMiddleware(t *testing.T) {
	sys := actor.NewActorSystem()
	var rootSenderCalls atomic.Int32
	sys.Root = sys.Root.WithSenderMiddleware(func(next actor.SenderFunc) actor.SenderFunc {
		return func(c actor.SenderContext, target *actor.PID, envelope *actor.MessageEnvelope) {
			if _, ok := envelope.Message.(string); ok {
				rootSenderCalls.Add(1)
			}
			next(c, target, envelope)
		}
	})

	done := make(chan struct{}, 1)
	r := sys.Root.Spawn(NewRoundRobinPool(1, actor.WithFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(string); ok {
			done <- struct{}{}
		}
	})))
	defer func() { _ = sys.Root.StopFuture(r).Wait() }()

	sys.Root.Send(r, "ping")
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for routee")
	}
	assert.Equal(t, int32(1), rootSenderCalls.Load())
}

func TestRouter_ConcurrentRoutingAndRouteeUpdates(_ *testing.T) {
	sys := actor.NewActorSystem()
	w1 := sys.Root.Spawn(actor.PropsFromFunc(func(actor.Context) {}))
	w2 := sys.Root.Spawn(actor.PropsFromFunc(func(actor.Context) {}))
	defer func() {
		_ = sys.Root.StopFuture(w1).Wait()
		_ = sys.Root.StopFuture(w2).Wait()
	}()

	routers := []*actor.PID{
		sys.Root.Spawn(NewRoundRobinGroup(w1)),
		sys.Root.Spawn(NewRandomGroup(w1)),
		sys.Root.Spawn(NewBroadcastGroup(w1)),
		sys.Root.Spawn(NewConsistentHashGroup(w1)),
	}

	for _, r := range routers {
		r := r
		defer func() { _ = sys.Root.StopFuture(r).Wait() }()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				sys.Root.Send(r, testHashMessage{key: "k"})
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				sys.Root.Send(r, &AddRoutee{PID: w2})
				sys.Root.Send(r, &RemoveRoutee{PID: w2})
			}
		}()
		wg.Wait()
	}
}
