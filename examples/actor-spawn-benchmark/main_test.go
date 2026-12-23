package main

import (
	"sync"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
)

func TestSpawnWorkloadResultAndReuse(t *testing.T) {
	system := actor.NewActorSystem()
	var mu sync.Mutex
	live := make(map[string]*actor.PID)
	previousProps := props
	props = actor.PropsFromProducer(newState, actor.WithMailbox(actor.Unbounded()), actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
		return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
			next(ctx, envelope)
			mu.Lock()
			defer mu.Unlock()
			switch envelope.Message.(type) {
			case *actor.Started:
				live[ctx.Self().Id] = ctx.Self()
			case *actor.Stopped:
				delete(live, ctx.Self().Id)
			}
		}
	}))
	defer func() {
		// Also clean up if the regression returns with unowned children.
		mu.Lock()
		remaining := make([]*actor.PID, 0, len(live))
		for _, pid := range live {
			remaining = append(remaining, pid)
		}
		mu.Unlock()
		for _, pid := range remaining {
			if err := system.Root.StopFuture(pid).Wait(); err != nil {
				t.Error(err)
			}
		}
		system.Shutdown()
		props = previousProps
	}()
	// Each run owns a new tree and joins its teardown. Reusing the system
	// must not mix either run's replies or accumulated sums.
	for _, workload := range []*request{
		{num: 0, size: 100, div: 10},
		{num: 100, size: 100, div: 10},
	} {
		result, _, err := runIteration(system, workload)
		if err != nil {
			t.Fatal(err)
		}
		want := 4950 + workload.num*100
		if result != want {
			t.Fatalf("sum = %d, want %d", result, want)
		}
		mu.Lock()
		remaining := len(live)
		mu.Unlock()
		if remaining != 0 {
			t.Fatalf("iteration left %d started actors without a stop notification", remaining)
		}
	}
}
