package actor_test

import (
	"context"
	"fmt"

	"github.com/asynkron/protoactor-go/actor"
)

// ExampleLifetimeContext captures the lifetime on the mailbox and passes only
// the standard Go context to a worker. The worker never reads actor state.
func ExampleLifetimeContext() {
	system := actor.NewActorSystem()
	defer system.Shutdown()
	workerExited := make(chan struct{})
	pid := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(*actor.Started); ok {
			lifetime := actor.LifetimeContext(ctx)
			go func(workerContext context.Context) {
				<-workerContext.Done()
				close(workerExited)
			}(lifetime)
		}
	}))
	_ = system.Root.StopFuture(pid).Wait()
	<-workerExited
	fmt.Println("worker exited")
	// Output: worker exited
}
