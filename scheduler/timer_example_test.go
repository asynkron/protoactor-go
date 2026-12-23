package scheduler_test

import (
	"fmt"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/scheduler"
)

var system = actor.NewActorSystem()

// Use the timer scheduler to repeatedly send messages to an actor.
func ExampleTimerScheduler_sendRepeatedly() {
	done := make(chan struct{})

	count := 0
	props := actor.PropsFromFunc(func(ctx actor.Context) {
		// Cancellation cannot recall messages already queued for this actor.
		if message, ok := ctx.Message().(string); ok && count < 2 {
			count++
			fmt.Println(count, message)
			if count == 2 {
				close(done)
			}
		}
	})

	pid := system.Root.Spawn(props)

	s := scheduler.NewTimerScheduler(system.Root)
	cancel := s.SendRepeatedly(1*time.Millisecond, 1*time.Millisecond, pid, "Hello")

	<-done
	cancel()
	if err := system.Root.StopFuture(pid).Wait(); err != nil {
		panic(err)
	}

	// Output:
	// 1 Hello
	// 2 Hello
}
