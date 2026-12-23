package cluster_test_tool

import (
	"testing"

	"github.com/asynkron/protoactor-go/cluster"
	"github.com/stretchr/testify/require"
)

func TestFixtureRemovalAndShutdownReleaseBorrowedMembers(t *testing.T) {
	fixture := NewBaseInMemoryClusterFixture(1)
	fixture.Initialize()
	t.Cleanup(fixture.ShutDown)
	first := fixture.GetMembers()[0]
	second := fixture.SpawnNode()
	borrowed := fixture.GetMembers()

	fixture.RemoveNode(first, true)
	require.Equal(t, []*cluster.Cluster{second}, fixture.GetMembers())
	// GetMembers exposes borrowed storage. Removal must release its old tail
	// reference while preserving the surviving member and its order.
	require.Nil(t, borrowed[1])
	fixture.ShutDown()
	require.Empty(t, fixture.GetMembers())
	require.Nil(t, borrowed[0])
}
