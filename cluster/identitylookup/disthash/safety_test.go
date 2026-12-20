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
		remote.Configure("127.0.0.1", 0),
		cluster.WithKinds(cluster.NewKind("worker", kindProps)),
	)
	c := cluster.New(sys, cfg)
	c.StartMember()
	defer c.Shutdown(true)

	pm := lookup.(*IdentityLookup).partitionManager
	require.NotNil(t, pm)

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
	time.Sleep(30 * time.Millisecond)

	reply, err := sys.Root.RequestFuture(pid, "ping", time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, "pong", reply)

	// Update topology via manager with a remote peer owning a specific identity and verify
	// placementActor rejects activation requests for identities owned by another member.
	remotePeer := &cluster.Member{Id: "remote-2", Host: "127.0.0.1", Port: 65000, Kinds: []string{"worker"}}
	localAddr := sys.Address()
	pm.onClusterTopology(&cluster.ClusterTopology{
		Members: []*cluster.Member{remotePeer},
	})
	req := &cluster.ActivationRequest{ClusterIdentity: cluster.NewClusterIdentity("owned-remotely", "worker")}
	res, err = sys.Root.RequestFuture(pm.placementActor, req, time.Second).Result()
	require.NoError(t, err)
	resp, ok = res.(*cluster.ActivationResponse)
	require.True(t, ok)
	assert.True(t, resp.Failed, "placementActor at %s must reject activation owned by remote member", localAddr)
}

type blockingActivatorProcess struct {
	sys      *actor.ActorSystem
	inFlight chan struct{}
	release  chan struct{}
}

func (b *blockingActivatorProcess) SendUserMessage(_ *actor.PID, message interface{}) {
	_, _, sender := actor.UnwrapEnvelope(message)
	select {
	case b.inFlight <- struct{}{}:
	default:
	}
	go func() {
		<-b.release
		if sender != nil {
			b.sys.Root.Send(sender, &cluster.ActivationResponse{Failed: true})
		}
	}()
}

func (b *blockingActivatorProcess) SendSystemMessage(*actor.PID, interface{}) {}
func (b *blockingActivatorProcess) Stop(*actor.PID)                           {}

func TestManager_GetDoesNotBlockTopologyUpdate(t *testing.T) {
	sys := actor.NewActorSystem()
	provider := test.NewTestProvider(test.NewInMemAgent())
	lookup := New()
	cfg := cluster.Configure("test-cluster", provider, lookup, remote.Configure("127.0.0.1", 0))
	c := cluster.New(sys, cfg)

	fakeProc := &blockingActivatorProcess{
		sys:      sys,
		inFlight: make(chan struct{}, 1),
		release:  make(chan struct{}),
	}
	sys.ProcessRegistry.RegisterAddressResolver(func(pid *actor.PID) (actor.Process, bool) {
		if pid != nil && pid.Address == "127.0.0.1:65123" {
			return fakeProc, true
		}
		return nil, false
	})

	pm := newPartitionManager(c)
	pm.Start()
	defer pm.Stop()

	// Point topology to a remote member handled by fakeProc whose RequestFuture stays parked until release.
	pm.onClusterTopology(&cluster.ClusterTopology{
		Members: []*cluster.Member{
			{Id: "remote-slow", Host: "127.0.0.1", Port: 65123, Kinds: []string{"worker"}},
		},
	})

	getDone := make(chan struct{})
	go func() {
		defer close(getDone)
		_ = pm.Get(cluster.NewClusterIdentity("id-1", "worker"))
	}()

	// Wait until pm.Get has sent ActivationRequest and is actively parked inside RequestFuture.Result().
	select {
	case <-fakeProc.inFlight:
	case <-time.After(time.Second):
		t.Fatal("expected Get to send ActivationRequest to fake remote activator")
	}

	// Topology update must acquire rdvMutex.Lock() immediately while Get is parked in RequestFuture.
	updated := make(chan struct{})
	go func() {
		pm.onClusterTopology(&cluster.ClusterTopology{Members: nil})
		close(updated)
	}()

	select {
	case <-updated:
	case <-time.After(500 * time.Millisecond):
		close(fakeProc.release)
		t.Fatal("onClusterTopology blocked on in-flight Get RPC")
	}

	// Release the parked Get RPC so the goroutine exits cleanly.
	close(fakeProc.release)
	select {
	case <-getDone:
	case <-time.After(time.Second):
		t.Fatal("Get did not finish after fake activator replied")
	}
}
