package disthash

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/test"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
)

func startPlacementMember(t *testing.T, lookup cluster.IdentityLookup, kinds ...*cluster.Kind) (*cluster.Cluster, *cluster.Member) {
	t.Helper()
	system := actor.NewActorSystem()
	config := cluster.Configure("interop", test.NewTestProvider(test.NewInMemAgent()), lookup,
		remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")), cluster.WithKinds(kinds...))
	member := cluster.New(system, config)
	member.StartMember()
	t.Cleanup(func() { member.Shutdown(false) })
	host, port, err := system.GetHostPort()
	require.NoError(t, err)
	return member, &cluster.Member{Id: system.ID, Host: host, Port: int32(port), Kinds: member.GetClusterKinds()}
}

// TestPlacementIdentityIsolation observes independent activations for identities
// whose public display strings collide, including after one activation stops.
func TestPlacementIdentityIsolation(t *testing.T) {
	for _, mode := range []struct {
		name   string
		lookup func() cluster.IdentityLookup
	}{{"Go", New}, {"DotNetCompatible", NewDotNetCompatible}} {
		t.Run(mode.name, func(t *testing.T) {
			kind := func(name string) *cluster.Kind {
				return cluster.NewKind(name, actor.PropsFromFunc(func(ctx actor.Context) {
					if _, ok := ctx.Message().(string); ok {
						ctx.Respond(name)
					}
				}))
			}
			member, _ := startPlacementMember(t, mode.lookup(), kind("a/b"), kind("a"))
			identities := []*cluster.ClusterIdentity{
				cluster.NewClusterIdentity("c", "a/b"),
				cluster.NewClusterIdentity("b/c", "a"),
			}
			lookup := func(identity *cluster.ClusterIdentity) *actor.PID {
				t.Helper()
				// Get bypasses the caller PID cache and exercises placement again.
				pid := member.Get(identity.Identity, identity.Kind)
				require.NotNil(t, pid)
				reply, err := member.ActorSystem.Root.RequestFuture(pid, "kind", time.Second).Result()
				require.NoError(t, err)
				require.Equal(t, identity.Kind, reply)
				return pid
			}
			first, second := lookup(identities[0]), lookup(identities[1])
			require.False(t, first.Equal(second))
			require.True(t, first.Equal(lookup(identities[0])))
			require.True(t, second.Equal(lookup(identities[1])))

			terminated := make(chan struct{}, 1)
			subscription := member.ActorSystem.EventStream.Subscribe(func(event any) {
				if stopped, ok := event.(*cluster.ActivationTerminated); ok && first.Equal(stopped.Pid) {
					terminated <- struct{}{}
				}
			})
			defer member.ActorSystem.EventStream.Unsubscribe(subscription)
			require.NoError(t, member.ActorSystem.Root.StopFuture(first).Wait())
			select {
			case <-terminated:
			case <-time.After(5 * time.Second): // Harness bound for termination propagation.
				t.Fatal("placement did not observe activation termination")
			}
			require.True(t, second.Equal(lookup(identities[1])))
			replacement := lookup(identities[0])
			require.False(t, first.Equal(replacement))
			require.True(t, replacement.Equal(lookup(identities[0])))
		})
	}
}

// TestClusterRequestAfterHostRemoval exercises the next request after supported
// membership removal, with a warm caller cache and one send attempt.
func TestClusterRequestAfterHostRemoval(t *testing.T) {
	for _, mode := range []struct {
		name   string
		lookup func() cluster.IdentityLookup
	}{{"Go", New}, {"DotNetCompatible", NewDotNetCompatible}} {
		t.Run(mode.name, func(t *testing.T) {
			caller, self := startPlacementMember(t, mode.lookup())
			echo := cluster.NewKind("echo", actor.PropsFromFunc(func(ctx actor.Context) {
				if payload, ok := ctx.Message().(*actor.PID); ok {
					ctx.Respond(actor.NewPID(ctx.ActorSystem().Address(), payload.Id+"/"+ctx.MessageHeader().Get("recovery")))
				}
			}))
			first, firstHost := startPlacementMember(t, mode.lookup(), echo)
			second, secondHost := startPlacementMember(t, mode.lookup(), echo)
			topology := cluster.Members{self, firstHost, secondHost}
			first.MemberList.UpdateClusterTopology(topology)
			second.MemberList.UpdateClusterTopology(topology)
			caller.MemberList.UpdateClusterTopology(topology)
			request := func(payload string) *actor.PID {
				t.Helper()
				message := &actor.MessageEnvelope{Message: actor.NewPID(self.Address(), payload)}
				message.SetHeader("recovery", "header")
				reply, err := caller.Request("same-identity", "echo", message, cluster.WithTimeout(3*time.Second),
					cluster.WithRetryCount(1), cluster.WithRetryAction(func(attempt int) int { return attempt + 1 }))
				require.NoError(t, err)
				pid, ok := reply.(*actor.PID)
				require.True(t, ok, "unexpected reply %T", reply)
				require.Equal(t, payload+"/header", pid.Id)
				return pid
			}
			before := request("before")
			require.Contains(t, []string{firstHost.Address(), secondHost.Address()}, before.Address)
			cached, ok := caller.PidCache.Get("same-identity", "echo")
			require.True(t, ok)
			require.Equal(t, before.Address, cached.Address)
			if before.Address == secondHost.Address() {
				first, second = second, first
				secondHost = firstHost
			}
			first.Shutdown(false)
			remaining := cluster.Members{self, secondHost}
			second.MemberList.UpdateClusterTopology(remaining)
			caller.MemberList.UpdateClusterTopology(remaining)
			_, ok = caller.PidCache.Get("same-identity", "echo")
			require.False(t, ok, "membership removal must evict the departed activation before the next request")
			require.Equal(t, secondHost.Address(), request("after").Address)
			replacement, ok := caller.PidCache.Get("same-identity", "echo")
			require.True(t, ok)
			require.False(t, cached.Equal(replacement))
		})
	}
}
