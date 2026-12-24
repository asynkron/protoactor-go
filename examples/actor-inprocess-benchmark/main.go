package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
)

// Msg is one ping or pong in the in-process workload.
type Msg struct {
	Sender *actor.PID
}

// Start supplies the peer PID and starts the workload.
type Start struct {
	Sender *actor.PID
}

type pingActor struct {
	completed    func()
	messageCount int
	batch        int
	batchSize    int
}

func pongActor(context actor.Context) {
	switch msg := context.Message().(type) {
	case *Msg:
		context.Send(msg.Sender, &Msg{Sender: context.Self()})
	}
}

func (state *pingActor) sendBatch(context actor.Context, sender *actor.PID) bool {
	if state.messageCount <= 0 {
		return false
	}

	var m interface{} = &Msg{
		Sender: context.Self(),
	}

	batchSize := min(state.batchSize, state.messageCount)
	for i := 0; i < batchSize; i++ {
		context.Send(sender, m)
	}

	state.messageCount -= batchSize
	state.batch = batchSize
	return true
}

// Receive advances batches and signals completion after the final reply.
func (state *pingActor) Receive(context actor.Context) {
	switch msg := context.Message().(type) {
	case *Start:
		if !state.sendBatch(context, msg.Sender) {
			state.completed()
		}

	case *Msg:
		state.batch--
		if state.batch > 0 {
			return
		}

		if !state.sendBatch(context, msg.Sender) {
			state.completed()
		}
	}
}

func newPingActor(completed func(), messageCount int, batchSize int) actor.Producer {
	return func() actor.Actor {
		return &pingActor{
			completed:    completed,
			messageCount: messageCount,
			batchSize:    batchSize,
		}
	}
}

var (
	baseline     = benchmark.Register(flag.CommandLine)
	cpuProfile   = flag.String("cpuprofile", "", "write cpu profile to file")
	memProfile   = flag.String("memprofile", "", "write heap profile to a new private file")
	blockProfile = flag.String("blockprof", "", "execute contention profiling and save results here")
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
		return baseline.ExecuteProfile(ctx, "ping", runBaseline, os.Stdout, benchmark.ProfileOptions{CPUPath: *cpuProfile, MemoryPath: *memProfile, BlockPath: *blockProfile})
	}
	if *memProfile != "" {
		return errors.New("ping memory profiling requires an unattended preset")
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

	// Check for lock contention profiling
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

	var wg sync.WaitGroup

	messageCount := 1000000
	batchSize := 100
	tps := []int{300, 400, 500, 600, 700, 800, 900}
	log.Println("Dispatcher Throughput			Elapsed Time			Messages per sec")
	for _, tp := range tps {

		d := actor.NewDefaultDispatcher(tp)

		clientProps := actor.
			PropsFromProducer(newPingActor(wg.Done, messageCount, batchSize),
				actor.WithMailbox(actor.Bounded(batchSize+10)),
				actor.WithDispatcher(d))
		rootContext := system.Root

		echoProps := actor.
			PropsFromFunc(pongActor,
				actor.WithMailbox(actor.Bounded(batchSize+10)),
				actor.WithDispatcher(d))

		clients := make([]*actor.PID, 0)
		echos := make([]*actor.PID, 0)
		clientCount := runtime.NumCPU() * 2
		for i := 0; i < clientCount; i++ {
			client := rootContext.Spawn(clientProps)
			echo := rootContext.Spawn(echoProps)
			clients = append(clients, client)
			echos = append(echos, echo)
			wg.Add(1)
		}
		start := time.Now()

		for i := 0; i < clientCount; i++ {
			client := clients[i]
			echo := echos[i]

			rootContext.Send(client, &Start{
				Sender: echo,
			})
		}

		wg.Wait()
		elapsed := time.Since(start)
		messagesPerSecond := float64(messageCount) * 2 * float64(clientCount) / elapsed.Seconds()
		log.Printf("			%v			%s			%.0f", tp, elapsed, messagesPerSecond)
		for i := 0; i < clientCount; i++ {
			client := clients[i]
			err = errors.Join(err, rootContext.StopFuture(client).Wait())
			echo := echos[i]
			err = errors.Join(err, rootContext.StopFuture(echo).Wait())
		}
		if err != nil {
			return err
		}
		runtime.GC()
		time.Sleep(2 * time.Second)
	}

	return nil
}
