package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime/pprof"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
)

type request struct {
	num  int
	size int
	div  int
}

var props = actor.PropsFromProducer(newState, actor.WithMailbox(actor.Unbounded()))

type state struct {
	childProps *actor.Props
	sum        int
	replies    int
	replyTo    *actor.PID
}

func newState() actor.Actor {
	return &state{}
}

// Receive divides the sum workload among owned children and combines replies.
func (s *state) Receive(ctx actor.Context) {
	switch msg := ctx.Message().(type) {
	case *request:
		if msg.size == 1 {
			ctx.Respond(msg.num)
			return
		}

		s.replies = msg.div
		s.replyTo = ctx.Sender()
		childProps := s.childProps
		if childProps == nil {
			childProps = props
		}
		for i := 0; i < msg.div; i++ {
			child := ctx.Spawn(childProps)
			ctx.Request(child, &request{
				num:  msg.num + i*(msg.size/msg.div),
				size: msg.size / msg.div,
				div:  msg.div,
			})
		}
	case int:
		s.sum += msg
		s.replies--
		if s.replies == 0 {
			ctx.Send(s.replyTo, s.sum)
		}
	}
}

var (
	baseline     = benchmark.Register(flag.CommandLine)
	cpuProfile   = flag.String("cpuprofile", "", "write cpu profile to file")
	memProfile   = flag.String("memprofile", "", "write mem profile to file")
	blockProfile = flag.String("blockprof", "", "write contention profile to a new private file (requires preset)")
)

func main() {
	flag.Parse()
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
	if baseline.Enabled() {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		return baseline.ExecuteProfile(ctx, "spawn", runBaseline, os.Stdout, benchmark.ProfileOptions{CPUPath: *cpuProfile, MemoryPath: *memProfile, BlockPath: *blockProfile})
	}
	if *blockProfile != "" {
		return errors.New("spawn block profiling requires an unattended preset")
	}
	if *cpuProfile != "" {
		file, createErr := os.Create(*cpuProfile)
		if createErr != nil {
			return createErr
		}
		defer func() { err = errors.Join(err, file.Close()) }()
		if err := pprof.StartCPUProfile(file); err != nil {
			return err
		}
		defer pprof.StopCPUProfile()
	}

	for i := 0; i < 10; i++ {
		system := actor.NewActorSystem()
		result, elapsed, err := runIteration(system, &request{
			num:  0,
			size: 1000000,
			div:  10,
		})
		system.Shutdown()
		if err != nil {
			return err
		}
		fmt.Printf("Result: %d in %d ms.\n", result, elapsed.Milliseconds())
	}

	if *memProfile != "" {
		file, err := os.Create(*memProfile)
		if err != nil {
			return err
		}
		return errors.Join(pprof.WriteHeapProfile(file), file.Close())
	}
	return nil
}

func runIteration(system *actor.ActorSystem, workload *request) (result int, elapsed time.Duration, err error) {
	_, expected, err := benchmark.Tree(workload.size, workload.div, workload.num)
	if err != nil {
		return 0, 0, err
	}
	root := system.Root
	start := time.Now()
	pid := root.Spawn(props)
	defer func() { err = errors.Join(err, root.StopFuture(pid).Wait()) }()
	response, err := root.RequestFuture(pid, workload, 10*time.Second).Result()
	if err != nil {
		return 0, 0, err
	}
	result, ok := response.(int)
	if !ok {
		return 0, 0, fmt.Errorf("unexpected result %T", response)
	}
	if err := benchmark.CheckSampleResult(result, expected); err != nil {
		return 0, 0, err
	}
	return result, time.Since(start), nil
}
