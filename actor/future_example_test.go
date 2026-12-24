package actor_test

import (
	"fmt"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

var system = actor.NewActorSystem()

func ExampleFuture_PipeTo() {
	var wg sync.WaitGroup
	wg.Add(1)

	// test actor that will be the target of the future PipeTo
	pid := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		// check if the message is a string and therefore
		// the "hello world" message piped from the future
		if m, ok := ctx.Message().(string); ok {
			fmt.Println(m)
			wg.Done()
		}
	}))

	f := actor.NewFuture(system, 50*time.Millisecond)
	f.PipeTo(pid)
	// resolve the future and pipe to waiting actor
	system.Root.Send(f.PID(), "hello world")
	wg.Wait()

	// Output: hello world
}

func ExampleResultWithEnvelope() {
	system := actor.NewActorSystem()
	defer system.Shutdown()
	responder := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if ctx.Message() == "request" {
			reply := &actor.MessageEnvelope{Message: "hello", Sender: ctx.Self()}
			reply.SetHeader("reply-id", "42")
			ctx.Respond(reply)
		}
	}))
	defer func() { _ = system.Root.StopFuture(responder).Wait() }()

	pending := system.Root.RequestFuture(responder, "request", time.Second)
	reply, err := actor.ResultWithEnvelope(pending)
	if err != nil {
		panic(err)
	}
	fmt.Println(reply.Message, reply.GetHeader("reply-id"))
	payload, err := pending.Result()
	if err != nil {
		panic(err)
	}
	fmt.Println(payload)

	// Output:
	// hello 42
	// hello
}
