package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func TestBaselineCancellationJoinsOwnedTree(t *testing.T) {
	c, err := benchmark.Preset("spawn", "smoke")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bounded, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	var mu sync.Mutex
	live := make(map[string]bool)
	tree := baselineProps(c.Throughput)
	tree.Configure(actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
		return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
			mu.Lock()
			switch envelope.Message.(type) {
			case *actor.Started:
				live[ctx.Self().Id] = true
			case *actor.Stopped:
				delete(live, ctx.Self().Id)
			}
			mu.Unlock()
			if request, ok := envelope.Message.(*request); ok && request.size == 1 {
				cancel() // Cancel only after descendants actually received work.
				return   // Withhold a leaf reply; success must be impossible.
			}
			next(ctx, envelope)
		}
	}))
	sample, err := runBaselineTree(bounded, c, tree)
	if !errors.Is(err, context.Canceled) || sample.Completed.Actors != 0 {
		t.Fatalf("cancelled tree returned %+v, %v", sample, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(live) != 0 {
		t.Fatalf("%d actors remained after tree cancellation", len(live))
	}
}

func TestBaselineRejectsIncorrectTreeResultAndJoins(t *testing.T) {
	c, err := benchmark.Preset("spawn", "smoke")
	if err != nil {
		t.Fatal(err)
	}
	for _, response := range []any{-1, "not a sum"} {
		stopped := make(chan struct{})
		tree := actor.PropsFromFunc(func(ctx actor.Context) {
			switch ctx.Message().(type) {
			case *request:
				ctx.Respond(response)
			case *actor.Stopped:
				close(stopped)
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		sample, err := runBaselineTree(ctx, c, tree)
		cancel()
		if err == nil || sample.Completed.Actors != 0 {
			t.Fatalf("incorrect result accepted: %+v, %v", sample, err)
		}
		select {
		case <-stopped:
		default:
			t.Fatal("failed tree was not joined")
		}
	}
}
