package actor

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type actorWithSupervisor struct {
	failures   int
	dispatcher Dispatcher
}

func (a *actorWithSupervisor) Receive(ctx Context) {
	if _, ok := ctx.Message().(*Started); ok {
		child := ctx.Spawn(PropsFromFunc(func(childCtx Context) {
			if _, ok := childCtx.Message().(string); ok {
				panic("child failed")
			}
		}, WithDispatcher(a.dispatcher)))
		ctx.Send(child, "fail")
	}
}

func (a *actorWithSupervisor) HandleFailure(_ *ActorSystem, supervisor Supervisor, child *PID, _ *RestartStatistics, _ interface{}, _ interface{}) {
	a.failures++
	supervisor.StopChildren(child)
}

func TestActorWithOwnSupervisorCanHandleFailure(t *testing.T) {
	system := NewActorSystem()
	t.Cleanup(system.Shutdown)
	dispatcher := &parityDispatcher{}
	parent := &actorWithSupervisor{dispatcher: dispatcher}
	pid := system.Root.Spawn(PropsFromProducer(func() Actor { return parent }, WithDispatcher(dispatcher)))
	dispatcher.drain(t)
	require.Equal(t, 1, parent.failures)
	system.Root.Stop(pid)
	dispatcher.drain(t)
}
