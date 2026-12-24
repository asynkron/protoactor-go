package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func TestBaselineCancellationJoinsBothPeers(t *testing.T) {
	c, err := benchmark.Preset("ping", "smoke")
	if err != nil {
		t.Fatal(err)
	}
	c.Parallelism, c.Batch, c.Mailbox = 1, 1, 2
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The deadline is a hang guard only. Cancellation is triggered by receipt
	// of actual workload, not by an assumed scheduling delay.
	bounded, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	stopped := make(chan struct{})
	var system *actor.ActorSystem
	var client *actor.PID
	sample, err := runPing(bounded, c, func(ctx actor.Context) {
		switch msg := ctx.Message().(type) {
		case *Msg:
			system, client = ctx.ActorSystem(), msg.Sender
			cancel() // Withhold the pong so this run cannot complete.
		case *actor.Stopped:
			close(stopped)
		}
	})
	if !errors.Is(err, context.Canceled) || sample.Completed.RoundTrips != 0 {
		t.Fatalf("cancelled ping returned %+v, %v", sample, err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("echo was not joined")
	}
	if system == nil || client == nil {
		t.Fatal("no actual ping was observed")
	}
	if _, exists := system.ProcessRegistry.Get(client); exists {
		t.Fatal("client still registered after cancellation")
	}
}
