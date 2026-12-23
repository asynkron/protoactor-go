package router

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func TestGroupRouters_RetireTerminatedMembers(t *testing.T) {
	strategies := []struct {
		name  string
		props func(...*actor.PID) *actor.Props
	}{
		{"broadcast", NewBroadcastGroup},
		{"random", NewRandomGroup},
		{"round-robin", NewRoundRobinGroup},
		{"consistent-hash", NewConsistentHashGroup},
	}
	for _, strategy := range strategies {
		t.Run(strategy.name, func(t *testing.T) {
			sys := actor.NewActorSystem()
			spawnMember := func() *actor.PID {
				pid := sys.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
					if _, ok := ctx.Message().(testHashMessage); ok {
						ctx.Respond(ctx.Self().Id)
					}
				}))
				t.Cleanup(func() { _ = sys.Root.StopFuture(pid).Wait() })
				return pid
			}
			initial, added, survivor := spawnMember(), spawnMember(), spawnMember()
			group := sys.Root.Spawn(strategy.props(initial, survivor))
			t.Cleanup(func() { _ = sys.Root.StopFuture(group).Wait() })
			members := func() []*actor.PID {
				t.Helper()
				result, err := sys.Root.RequestFuture(group, &GetRoutees{}, testTimeout).Result()
				require.NoError(t, err)
				return result.(*Routees).PIDs
			}
			sys.Root.Send(group, &AddRoutee{PID: added})
			require.ElementsMatch(t, []*actor.PID{initial, added, survivor}, members())

			proc, ok := sys.ProcessRegistry.Get(group)
			require.True(t, ok)
			for _, dead := range []*actor.PID{initial, added} {
				require.NoError(t, sys.Root.StopFuture(dead).Wait())
				// Enqueue the notification explicitly before the membership request:
				// StopFuture alone does not join the watcher's mailbox. System messages
				// precede the subsequent user request, without sleeps or polling.
				proc.SendSystemMessage(group, &actor.Terminated{Who: dead})
				proc.SendSystemMessage(group, &actor.Terminated{Who: dead})
			}
			proc.SendSystemMessage(group, &actor.Terminated{Who: sys.NewLocalPID("unknown")})
			require.ElementsMatch(t, []*actor.PID{survivor}, members())

			for i := 0; i < 4; i++ {
				result, err := sys.Root.RequestFuture(group, testHashMessage{key: "member"}, testTimeout).Result()
				require.NoError(t, err)
				require.Equal(t, survivor.Id, result)
			}

			// Explicit removal and group shutdown must leave live external actors usable.
			sys.Root.Send(group, &RemoveRoutee{PID: survivor})
			require.Empty(t, members())
			live := spawnMember()
			sys.Root.Send(group, &AddRoutee{PID: live})
			require.ElementsMatch(t, []*actor.PID{live}, members())
			require.NoError(t, sys.Root.StopFuture(group).Wait())
			for _, external := range []*actor.PID{survivor, live} {
				result, err := sys.Root.RequestFuture(external, testHashMessage{key: "alive"}, testTimeout).Result()
				require.NoError(t, err)
				require.Equal(t, external.Id, result)
			}
		})
	}
}
