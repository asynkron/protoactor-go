package test

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
)

func lifecycleCluster(p *Provider) *cluster.Cluster {
	system := actor.NewActorSystem()
	config := cluster.Configure("lifecycle", p, nil, remote.Configure("127.0.0.1", 8000, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := cluster.New(system, config)
	system.ProcessRegistry.Address = "127.0.0.1:8000"

	return c
}

func TestProviderShutdownRemovesSubscriptionAndStopsTTLLoop(t *testing.T) {
	for _, member := range []bool{false, true} {
		name := "client"
		if member {
			name = "member"
		}
		t.Run(name, func(t *testing.T) {
			agent := NewInMemAgent()
			p := NewTestProvider(agent, WithTestProviderRefreshTTL(time.Hour))
			c := lifecycleCluster(p)
			if member {
				require.NoError(t, p.StartMember(c))
				require.Len(t, agent.GetStatusHealth(), 1)
			} else {
				require.NoError(t, p.StartClient(c))
			}
			t.Cleanup(func() { _ = p.Shutdown(true) })
			require.NoError(t, p.Shutdown(true))
			if member {
				select {
				case <-p.ttlDone:
				default:
					t.Fatal("TTL worker outlived shutdown")
				}
			}
			// Mutating the registry after shutdown must leave the stopped cluster
			// alone, while still notifying another live subscriber.
			before := c.MemberList.Members()
			notified := false
			agent.SubscribeStatusUpdate(func() { notified = true })
			agent.RegisterService(NewAgentServiceStatus("other", "127.0.0.1", 8001, nil))
			require.True(t, notified)
			require.Same(t, before, c.MemberList.Members())
			require.Len(t, agent.GetStatusHealth(), 1)
			require.NoError(t, p.Shutdown(true))
		})
	}
}
