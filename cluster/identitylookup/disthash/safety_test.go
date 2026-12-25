package disthash

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/test"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlacementActor_HardeningAndSpoofProtection(t *testing.T) {
	sys := actor.NewActorSystem()
	provider := test.NewTestProvider(test.NewInMemAgent())
	lookup := New()
	kindProps := actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(string); ok {
			ctx.Respond("pong")
		}
	})
	cfg := cluster.Configure(
		"test-cluster",
		provider,
		lookup,
		remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")),
		cluster.WithKinds(cluster.NewKind("worker", kindProps)),
	)
	c := cluster.New(sys, cfg)
	c.StartMember()
	defer c.Shutdown(true)

	pm := lookup.(*IdentityLookup).partitionManager
	require.NotNil(t, pm)
	require.Nil(t, pm.Get(nil))

	// Nil ClusterIdentity must return Failed: true without panicking.
	res, err := sys.Root.RequestFuture(pm.placementActor, &cluster.ActivationRequest{ClusterIdentity: nil}, time.Second).Result()
	require.NoError(t, err)
	resp, ok := res.(*cluster.ActivationResponse)
	require.True(t, ok)
	assert.True(t, resp.Failed)

	// Activate a valid virtual actor on this node.
	pid := c.Get("worker-1", "worker")
	require.NotNil(t, pid)

	// Send a forged raw *cluster.ClusterTopology{Members: nil} directly to placementActor;
	// it must be ignored so the active virtual actor is NOT poisoned.
	sys.Root.Send(pm.placementActor, &cluster.ClusterTopology{Members: nil})
	// A second request is a mailbox barrier for the raw topology message.
	current := c.Get("worker-1", "worker")
	require.True(t, pid.Equal(current))

	reply, err := sys.Root.RequestFuture(pid, "ping", time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, "pong", reply)

	// Kubernetes can publish the pod IP while the actor system advertises
	// a DNS name. Both placement and rebalancing must recognize the local ID.
	pm.onClusterTopology(&cluster.ClusterTopology{Members: cluster.Members{
		{Id: sys.ID, Host: "pod-alias", Port: 8080, Kinds: []string{"worker"}},
	}})
	activation := &cluster.ActivationRequest{ClusterIdentity: cluster.NewClusterIdentity("worker-1", "worker")}
	res, err = sys.Root.RequestFuture(pm.placementActor, activation, time.Second).Result()
	require.NoError(t, err)
	require.True(t, pid.Equal(res.(*cluster.ActivationResponse).Pid))
	reply, err = sys.Root.RequestFuture(pid, "ping", time.Second).Result()
	require.NoError(t, err)
	require.Equal(t, "pong", reply)

	// Update topology via manager with a remote peer owning a specific identity and verify
	// placementActor rejects activation requests for identities owned by another member.
	remotePeer := &cluster.Member{Id: "remote-2", Host: "127.0.0.1", Port: 65000, Kinds: []string{"worker"}}
	localAddr := sys.Address()
	pm.onClusterTopology(&cluster.ClusterTopology{
		Members: []*cluster.Member{nil, remotePeer},
	})
	req := &cluster.ActivationRequest{ClusterIdentity: cluster.NewClusterIdentity("owned-remotely", "worker")}
	res, err = sys.Root.RequestFuture(pm.placementActor, req, time.Second).Result()
	require.NoError(t, err)
	resp, ok = res.(*cluster.ActivationResponse)
	require.True(t, ok)
	assert.True(t, resp.Failed, "placementActor at %s must reject activation owned by remote member", localAddr)
}
