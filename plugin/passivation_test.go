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
	stopped chan struct{}
}

func (a *passivatingActor) Receive(ctx actor.Context) {
	if _, ok := ctx.Message().(*actor.Stopped); ok {
		close(a.stopped)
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
