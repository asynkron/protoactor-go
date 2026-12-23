package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime/pprof"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

type request struct {
	num  int
	size int
	div  int
}

var props = actor.PropsFromProducer(newState, actor.WithMailbox(actor.Unbounded()))

type state struct {
	sum     int
	replies int
	replyTo *actor.PID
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
		for i := 0; i < msg.div; i++ {
			child := ctx.Spawn(props)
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
	cpuProfile = flag.String("cpuprofile", "", "write cpu profile to file")
	memProfile = flag.String("memprofile", "", "write mem profile to file")
)

func main() {
	flag.Parse()
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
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
	return result, time.Since(start), nil
}
