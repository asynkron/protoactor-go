package stream

import "github.com/asynkron/protoactor-go/actor"

// stopStream uses the same watch/stop protocol as RootContext.StopFuture, without
// its timeout: a timeout cannot establish that closing the producer's output is
// safe. Keep the resolved process so watch and stop address the same owner.
func stopStream(system *actor.ActorSystem, pid *actor.PID) {
	stopped := actor.NewFuture(system, -1)
	process, _ := system.ProcessRegistry.Get(pid)
	process.SendSystemMessage(pid, &actor.Watch{Watcher: stopped.PID()})
	process.Stop(pid)
	_ = stopped.Wait()
}
