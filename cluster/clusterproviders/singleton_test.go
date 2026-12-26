package clusterproviders_test

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/etcd"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/zk"
	"github.com/stretchr/testify/require"
)

func TestSingletonSchedulerRoleNotifications(t *testing.T) {
	type schedulerActions struct {
		fromFunc     func(actor.ReceiveFunc)
		fromProducer func(actor.Producer)
		leader       func()
		follower     func()
	}
	providers := []struct {
		name string
		new  func(*actor.RootContext) schedulerActions
	}{
		{
			name: "etcd",
			new: func(root *actor.RootContext) schedulerActions {
				scheduler := etcd.NewSingletonScheduler(root)
				return schedulerActions{
					fromFunc:     func(receive actor.ReceiveFunc) { scheduler.FromFunc(receive) },
					fromProducer: func(producer actor.Producer) { scheduler.FromProducer(producer) },
					leader:       func() { scheduler.OnRoleChanged(etcd.Leader) },
					follower:     func() { scheduler.OnRoleChanged(etcd.Follower) },
				}
			},
		},
		{
			name: "zk",
			new: func(root *actor.RootContext) schedulerActions {
				scheduler := zk.NewSingletonScheduler(root)
				return schedulerActions{
					fromFunc:     func(receive actor.ReceiveFunc) { scheduler.FromFunc(receive) },
					fromProducer: func(producer actor.Producer) { scheduler.FromProducer(producer) },
					leader:       func() { scheduler.OnRoleChanged(zk.Leader) },
					follower:     func() { scheduler.OnRoleChanged(zk.Follower) },
				}
			},
		},
	}
	for _, provider := range providers {
		t.Run(provider.name, func(t *testing.T) {
			system := actor.NewActorSystem()
			t.Cleanup(system.Shutdown)
			// Run real actor mailboxes inline so returning from a role notification
			// is an observation boundary, including the absence of extra starts.
			root := system.Root.Copy().WithSpawnMiddleware(func(next actor.SpawnFunc) actor.SpawnFunc {
				return func(system *actor.ActorSystem, id string, props *actor.Props, parent actor.SpawnerContext) (*actor.PID, error) {
					return next(system, id, props.Clone(actor.WithDispatcher(actor.NewSynchronizedDispatcher(300))), parent)
				}
			})
			scheduler := provider.new(root)
			var events []string
			var started, stopped []*actor.PID
			receive := func(name string) actor.ReceiveFunc {
				return func(ctx actor.Context) {
					switch ctx.Message().(type) {
					case *actor.Started:
						events = append(events, "start:"+name)
						started = append(started, ctx.Self())
					case *actor.Stopped:
						events = append(events, "stop:"+name)
						stopped = append(stopped, ctx.Self())
					}
				}
			}
			t.Cleanup(func() {
				// Also clean up orphaned actors if a regression causes an assertion to fail.
				for _, pid := range started {
					root.Stop(pid)
				}
			})

			scheduler.follower()
			scheduler.leader()
			scheduler.leader()
			scheduler.follower()
			require.Empty(t, events, "empty schedulers must be safe")

			scheduler.fromFunc(receive("function"))
			scheduler.fromProducer(func() actor.Actor { return receive("producer") })
			scheduler.leader()
			want := []string{"start:function", "start:producer"}
			require.Equal(t, want, events)
			scheduler.leader()
			require.Equal(t, want, events, "repeated leadership must retain the original actors")

			// Registration alone has never spawned an actor. A later Leader
			// notification starts the new registration without replacing the old ones.
			scheduler.fromFunc(receive("late"))
			require.Equal(t, want, events)
			scheduler.leader()
			want = append(want, "start:late")
			require.Equal(t, want, events)
			scheduler.leader()
			require.Equal(t, want, events)

			scheduler.follower()
			want = append(want, "stop:function", "stop:producer", "stop:late")
			require.Equal(t, want, events)
			require.Equal(t, started, stopped, "demotion must stop every actor from this leadership period")
			scheduler.follower()
			require.Equal(t, want, events)

			scheduler.leader()
			want = append(want, "start:function", "start:producer", "start:late")
			require.Equal(t, want, events)
			require.NotEqual(t, started[0], started[3], "reacquisition must start a new actor")
			scheduler.leader()
			require.Equal(t, want, events)
			scheduler.follower()
			want = append(want, "stop:function", "stop:producer", "stop:late")
			require.Equal(t, want, events)
			require.Equal(t, started, stopped)
		})
	}
}
