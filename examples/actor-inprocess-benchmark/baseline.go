package main

import (
	"context"
	"errors"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func runBaseline(ctx context.Context, c benchmark.Config) (benchmark.Sample, error) {
	return runPing(ctx, c, pongActor)
}

func runPing(ctx context.Context, c benchmark.Config, echo func(actor.Context)) (sample benchmark.Sample, err error) {
	if _, err = c.Expected(); err != nil {
		return sample, err
	}
	setup := time.Now()
	system := actor.NewActorSystem()
	root := benchmark.InstrumentRoot(ctx, system.Root)
	clients := make([]*actor.PID, 0, c.Parallelism)
	echos := make([]*actor.PID, 0, c.Parallelism)
	defer func() {
		teardown := time.Now()
		// Stop both peers before joining; no client or echo may outlive return.
		err = errors.Join(err, benchmark.StopAll(system, append(clients, echos...)))
		system.Shutdown()
		sample.TeardownNS = time.Since(teardown).Nanoseconds()
	}()
	ready := make(chan struct{}, 2*c.Parallelism)
	completed := make(chan struct{}, c.Parallelism)
	dispatcher := actor.NewDefaultDispatcher(c.Throughput)
	instrument := benchmark.InstrumentProps(ctx, func(message any) string {
		switch message.(type) {
		case *Start:
			return "ping.start"
		case *Msg:
			return "ping.message"
		default:
			return ""
		}
	})
	clientProps := actor.PropsFromProducer(newPingActor(func() { completed <- struct{}{} }, c.Size, c.Batch),
		actor.WithMailbox(actor.Bounded(c.Mailbox)), actor.WithDispatcher(dispatcher), benchmark.Ready(ready), instrument)
	echoProps := actor.PropsFromFunc(echo, actor.WithMailbox(actor.Bounded(c.Mailbox)), actor.WithDispatcher(dispatcher), benchmark.Ready(ready), instrument)
	for i := 0; i < c.Parallelism; i++ {
		if err = ctx.Err(); err != nil {
			return sample, err
		}
		clients = append(clients, root.Spawn(clientProps))
		echos = append(echos, root.Spawn(echoProps))
	}
	for i := 0; i < 2*c.Parallelism; i++ {
		select {
		case <-ready:
		case <-ctx.Done():
			return sample, ctx.Err()
		}
	}
	sample.SetupNS = time.Since(setup).Nanoseconds()
	start := time.Now()
	sample.StartedAt = start.UTC()
	defer func() {
		end := time.Now()
		sample.EndedAt, sample.ElapsedNS = end.UTC(), end.Sub(start).Nanoseconds()
	}()
	for i, client := range clients {
		root.Send(client, &Start{Sender: echos[i]})
	}
	for range clients {
		select {
		case <-completed:
			sample.Completed.RoundTrips += int64(c.Size)
			sample.Completed.Messages += 2 * int64(c.Size)
		case <-ctx.Done():
			return sample, ctx.Err()
		}
	}
	return sample, ctx.Err()
}
