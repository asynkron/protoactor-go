package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/pprof"
	"time"

	"remotebenchmark/messages"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
)

type localActor struct {
	count        int
	completed    chan<- struct{}
	messageCount int
}

// Receive signals completion after the configured number of pong replies.
func (state *localActor) Receive(ctx actor.Context) {
	if _, ok := ctx.Message().(*messages.Pong); ok {
		state.count++
		if state.count == state.messageCount {
			close(state.completed)
		}
	}
}

var (
	cpuProfile   = flag.String("cpuprofile", "", "write cpu profile to file")
	blockProfile = flag.String("blockprof", "", "execute contention profiling and save results here")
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
	if *blockProfile != "" {
		file, createErr := os.Create(*blockProfile)
		if createErr != nil {
			return createErr
		}
		runtime.SetBlockProfileRate(1)
		defer func() {
			runtime.SetBlockProfileRate(0)
			err = errors.Join(err, pprof.Lookup("block").WriteTo(file, 0), file.Close())
		}()
	}

	system := actor.NewActorSystem()
	defer system.Shutdown()
	transport := remote.NewRemote(system, remote.Configure("127.0.0.1", 8081))
	transport.Start()
	defer transport.Shutdown(true)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	// Ctrl+C cancels the synchronous sender. Iteration cleanup completes before
	// the deferred transport shutdown; there is no detached benchmark loop.
	return runBenchmark(ctx, system, transport, "127.0.0.1:12000", 1000000)
}

func runBenchmark(ctx context.Context, system *actor.ActorSystem, transport *remote.Remote, address string, messageCount int) error {
	for ctx.Err() == nil {
		elapsed, err := runIteration(ctx, system, transport, address, messageCount)
		if err != nil {
			if ctx.Err() != nil && err == ctx.Err() {
				return nil
			}
			return err
		}
		log.Printf("Completed %d ping/pong pairs in %s; %.0f messages/sec", messageCount, elapsed, float64(messageCount)*2/elapsed.Seconds())
	}
	return nil
}

func runIteration(ctx context.Context, system *actor.ActorSystem, transport *remote.Remote, address string, messageCount int) (elapsed time.Duration, err error) {
	if messageCount <= 0 {
		return 0, errors.New("message count must be positive")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	completed := make(chan struct{})
	root := system.Root
	pid := root.Spawn(actor.PropsFromProducer(func() actor.Actor {
		return &localActor{completed: completed, messageCount: messageCount}
	}, actor.WithMailbox(actor.Bounded(messageCount))))
	defer func() {
		if stopErr := root.StopFuture(pid).Wait(); stopErr != nil {
			err = errors.Join(err, stopErr)
		}
	}()

	// Spawn has no context parameter. Its own timeout bounds cancellation here.
	response, err := transport.Spawn(address, "echo", 5*time.Second)
	if err != nil {
		return 0, err
	}
	if response == nil || response.StatusCode != 0 || response.Pid == nil {
		return 0, fmt.Errorf("remote spawn failed: %v", response)
	}
	remotePID := response.Pid
	defer func() {
		// StopFuture routes remote watches through a separate endpoint actor,
		// so Stop can overtake Watch. Enqueue both on the same writer instead.
		stopped := actor.NewFuture(system, 10*time.Second)
		transport.SendMessage(remotePID, nil, &actor.Watch{Watcher: stopped.PID()}, nil, -1)
		root.Stop(remotePID)
		if stopErr := stopped.Wait(); stopErr != nil {
			err = errors.Join(err, fmt.Errorf("stop remote benchmark actor: %w", stopErr))
		}
	}()
	_, err = root.RequestFuture(remotePID, &messages.StartRemote{Sender: pid}, 5*time.Second).Result()
	if err != nil {
		return 0, err
	}

	start := time.Now()
	message := &messages.Ping{}
	for i := 0; i < messageCount; i++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		root.Send(remotePID, message)
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-completed:
		return time.Since(start), nil
	}
}
