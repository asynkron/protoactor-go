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

func TestPlacementActorUnknownKind(t *testing.T) {
	system := actor.NewActorSystem()
	defer system.Shutdown()
	provider := test.NewTestProvider(test.NewInMemAgent())
	config := cluster.Configure("test-cluster", provider, New(), remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := cluster.New(system, config)

	manager := newPartitionManager(c)
	manager.Start()
	defer manager.Stop()

	identity := &cluster.ClusterIdentity{Identity: "abc", Kind: "unknown"}
	request := &cluster.ActivationRequest{ClusterIdentity: identity}
	response, err := system.Root.RequestFuture(manager.placementActor, request, time.Second).Result()
	require.NoError(t, err)
	activation, ok := response.(*cluster.ActivationResponse)
	require.True(t, ok)
	require.True(t, activation.Failed)
	require.Nil(t, activation.Pid)
}

func TestManagerTopologyProgressWhileActivationPending(t *testing.T) {
	system := actor.NewActorSystem()
	// Use a network-shaped local registry address; no socket or remote is started.
	system.ProcessRegistry.Address = "127.0.0.1:12345"
	defer system.Shutdown()
	manager := newPartitionManager(&cluster.Cluster{ActorSystem: system})
	requests := make(chan *actor.PID, 1)
	placement, err := system.Root.SpawnNamed(actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(*cluster.ActivationRequest); ok {
			// Capture the real future's sender; the test controls response completion.
			requests <- ctx.Sender()
		}
	}), PartitionActivatorActorName)
	require.NoError(t, err)
	defer func() { require.NoError(t, system.Root.StopFuture(placement).Wait()) }()
	manager.placementActor = placement
	manager.onClusterTopology(&cluster.ClusterTopology{Members: []*cluster.Member{
		{Id: "local", Host: "127.0.0.1", Port: 12345, Kinds: []string{"kind"}},
	}})

	identity := &cluster.ClusterIdentity{Identity: "pending", Kind: "kind"}
	result := make(chan *actor.PID, 1)
	go func() { result <- manager.Get(identity) }()
	deadline := time.NewTimer(10 * time.Second) // Harness bound, not a latency assertion.
	defer deadline.Stop()
	var sender *actor.PID
	select {
	case sender = <-requests:
	case <-deadline.C:
		t.Fatal("activation request did not reach its owner")
	}

	updated := make(chan struct{})
	go func() {
		manager.onClusterTopology(&cluster.ClusterTopology{})
		close(updated)
	}()
	select {
	case <-updated:
	case <-deadline.C:
		t.Fatal("topology update blocked on a pending activation")
	}

	// Complete the old routing snapshot only after the new topology is installed.
	// It may still return its response; subsequent lookups use the new topology.
	expected := actor.NewPID(system.Address(), "activated")
	system.Root.Send(sender, &cluster.ActivationResponse{Pid: expected})
	select {
	case pid := <-result:
		require.True(t, expected.Equal(pid), "want activation response %v, got %v", expected, pid)
	case <-deadline.C:
		t.Fatal("controlled activation response did not complete lookup")
	}
	require.Nil(t, manager.Get(identity), "new lookups must see the empty topology")
}
