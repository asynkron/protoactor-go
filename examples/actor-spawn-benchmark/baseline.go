package main

import (
	"context"
	"errors"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func baselineProps(throughput int, options ...actor.PropsOption) *actor.Props {
	var tree *actor.Props
	tree = actor.PropsFromProducer(func() actor.Actor { return &state{childProps: tree} },
		actor.WithMailbox(actor.Unbounded()), actor.WithDispatcher(actor.NewDefaultDispatcher(throughput)))
	for _, option := range options {
		option(tree)
	}
	return tree
}

func runBaseline(ctx context.Context, c benchmark.Config) (benchmark.Sample, error) {
	instrument := benchmark.InstrumentProps(ctx, func(message any) string {
		switch message.(type) {
		case *request:
			return "spawn.request"
		case int:
			return "spawn.result"
		default:
			return ""
		}
	})
	return runBaselineTree(ctx, c, baselineProps(c.Throughput, instrument))
}

func runBaselineTree(ctx context.Context, c benchmark.Config, tree *actor.Props) (sample benchmark.Sample, err error) {
	want, err := c.Expected()
	if err != nil {
		return sample, err
	}
	setup := time.Now()
	system := actor.NewActorSystem()
	root := benchmark.InstrumentRoot(ctx, system.Root)
	pids := make([]*actor.PID, 0, c.Parallelism+1)
	defer func() {
		teardown := time.Now()
		err = errors.Join(err, benchmark.StopAll(system, pids))
		system.Shutdown()
		sample.TeardownNS = time.Since(teardown).Nanoseconds()
	}()
	// This response owner avoids an unjoined future waiter on cancellation.
	responses := make(chan any, c.Parallelism)
	ready := make(chan struct{}, 1)
	collector := root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		switch ctx.Message().(type) {
		case *actor.Started, *actor.Stopping, *actor.Stopped:
			return
		default:
			responses <- ctx.Message()
		}
	}, benchmark.Ready(ready)))
	pids = append(pids, collector)
	select {
	case <-ready:
	case <-ctx.Done():
		return sample, ctx.Err()
	}
	sample.SetupNS = time.Since(setup).Nanoseconds()
	start := time.Now()
	sample.StartedAt = start.UTC()
	defer func() {
		end := time.Now()
		sample.EndedAt, sample.ElapsedNS = end.UTC(), end.Sub(start).Nanoseconds()
	}()
	// Root and descendant spawning are intentionally part of measured tree work.
	for i := 0; i < c.Parallelism; i++ {
		if err = ctx.Err(); err != nil {
			return sample, err
		}
		pid := root.Spawn(tree)
		pids = append(pids, pid)
		root.RequestWithCustomSender(pid, &request{size: c.Size, div: c.Divisor}, collector)
	}
	for i := 0; i < c.Parallelism; i++ {
		select {
		case response := <-responses:
			if err = benchmark.CheckSampleResult(response, want.Result/int64(c.Parallelism)); err != nil {
				return sample, err
			}
			sample.Completed.Add(benchmark.Work{Leaves: int64(c.Size), Actors: want.Actors / int64(c.Parallelism), Result: int64(response.(int))})
		case <-ctx.Done():
			return sample, ctx.Err()
		}
	}
	return sample, ctx.Err()
}
