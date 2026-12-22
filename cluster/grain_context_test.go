package cluster

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/testkit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test that a virtual actor (cluster kind) can access its ClusterIdentity via the
// context extension and also obtain the Cluster instance.
func TestVirtualActorContextHasClusterIdentity(t *testing.T) {
	cp := newInmemoryProvider()
	probe := testkit.NewTestProbe()
	var probePID *actor.PID

	kindName := "kind"
	actorID := "myactor"

	// Actor stores the ClusterIdentity and Cluster when it receives the
	// system generated ClusterInit message.
	kind := NewKind(kindName, actor.PropsFromFunc(func(ctx actor.Context) {
		switch ctx.Message().(type) {
		case *ClusterInit:
			ctx.Send(probePID, GetClusterIdentity(ctx))
			ctx.Send(probePID, GetCluster(ctx.ActorSystem()))
		}
	}))

	c := newClusterForTest("mycluster", cp, WithKinds(kind))
	c.StartMember()
	defer c.Shutdown(true)
	cp.publishClusterTopologyEvent()

	// Spawn returns a usable PID before the probe processes Started.
	probePID = c.ActorSystem.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return probe }))

	pid := c.Get(actorID, kindName)
	require.NotNil(t, pid)

	ci, err := testkit.GetNextMessageOf[*ClusterIdentity](probe, time.Second)
	require.NoError(t, err)
	require.NotNil(t, ci)
	assert.Equal(t, actorID, ci.Identity)
	assert.Equal(t, kindName, ci.Kind)

	cl, err := testkit.GetNextMessageOf[*Cluster](probe, time.Second)
	require.NoError(t, err)
	assert.Same(t, c, cl)
}
