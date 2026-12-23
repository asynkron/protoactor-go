package plugin

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

type passivatingActor struct {
	PassivationHolder
	started chan struct{}
	stopped chan struct{}
}

func (a *passivatingActor) Receive(ctx actor.Context) {
	switch message := ctx.Message().(type) {
	case *actor.Started:
		if a.started != nil {
			a.started <- struct{}{}
		}
	case *actor.Stopped:
		close(a.stopped)
	case string:
		if message == "restart" {
			panic("restart the actor for the lifecycle regression")
		}
	}
}

func requireRunning(t *testing.T, stopped <-chan struct{}) {
	t.Helper()
	select {
	case <-stopped:
		t.Fatal("actor stopped before its active deadline")
	default:
	}
}

func TestPassivationRenewsOnActivity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := actor.NewActorSystem()
		defer system.Shutdown()
		stopped := make(chan struct{})
		props := actor.PropsFromProducer(func() actor.Actor {
			return &passivatingActor{stopped: stopped}
		}, actor.WithReceiverMiddleware(Use(&PassivationPlugin{Duration: time.Minute})))
		pid := system.Root.Spawn(props)
		synctest.Wait()
		time.Sleep(40 * time.Second) // virtual time, not a machine-speed assertion
		system.Root.Send(pid, "activity")
		synctest.Wait()
		time.Sleep(40 * time.Second)
		synctest.Wait()
		requireRunning(t, stopped)
		time.Sleep(20 * time.Second)
		synctest.Wait()
		select {
		case <-stopped:
		default:
			t.Fatal("actor did not passivate at its renewed deadline")
		}
	})
}

func TestPassivationCancelAndReinitialize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := actor.NewActorSystem()
		defer system.Shutdown()
		stopped := make(chan struct{})
		pid := system.Root.Spawn(actor.PropsFromProducer(func() actor.Actor {
			return &passivatingActor{stopped: stopped}
		}))
		synctest.Wait()
		var holder PassivationHolder
		holder.Cancel() // cancellation before initialization is harmless
		holder.Init(system, pid, time.Minute)
		holder.Cancel()
		holder.Cancel()
		holder.Reset(time.Second)
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		requireRunning(t, stopped)

		holder.Init(system, pid, time.Second)
		holder.Init(system, pid, time.Minute)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		requireRunning(t, stopped)
		holder.Cancel()
		time.Sleep(time.Minute)
		synctest.Wait()
		requireRunning(t, stopped)
		require.NoError(t, system.Root.StopFuture(pid).Wait())
	})
}

func TestPassivationRestartDiscardsOldDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := actor.NewActorSystem()
		defer system.Shutdown()
		started := make(chan struct{}, 1)
		stopped := make(chan struct{})
		props := actor.PropsFromProducer(func() actor.Actor {
			return &passivatingActor{started: started, stopped: stopped}
		}, actor.WithReceiverMiddleware(Use(&PassivationPlugin{Duration: time.Minute})))
		pid := system.Root.Spawn(props)
		<-started
		time.Sleep(40 * time.Second)
		system.Root.Send(pid, "restart")
		<-started // replacement has initialized its own passivation lifecycle
		time.Sleep(40 * time.Second)
		system.Root.Send(pid, "activity")
		synctest.Wait()
		time.Sleep(30 * time.Second) // past the old incarnation's deadline
		synctest.Wait()
		requireRunning(t, stopped)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		select {
		case <-stopped:
		default:
			t.Fatal("replacement actor did not passivate at its renewed deadline")
		}
	})
}
