package disthash

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestPublisherCancellationDuringActivation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := actor.NewActorSystem()
		system.ProcessRegistry.Address = "127.0.0.1:12345" // Local routing, no listener.
		t.Cleanup(system.Shutdown)
		lookup := &IdentityLookup{}
		config := cluster.Configure("cancel-activation", nil, lookup,
			remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
		node := cluster.New(system, config)
		node.IdentityLookup = lookup
		manager := newPartitionManager(node)
		lookup.partitionManager = manager

		admitted := make(chan *actor.PID, 2)
		placement, err := system.Root.SpawnNamed(actor.PropsFromFunc(func(ctx actor.Context) {
			if _, ok := ctx.Message().(*cluster.ActivationRequest); ok {
				admitted <- ctx.Sender()
			}
		}), PartitionActivatorActorName)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, system.Root.StopFuture(placement).Wait()) })
		manager.onClusterTopology(&cluster.ClusterTopology{Members: []*cluster.Member{
			{Id: "local", Host: "127.0.0.1", Port: 12345, Kinds: []string{cluster.TopicActorKind}},
		}})

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		completed := make(chan error, 1)
		go func() {
			_, err := node.Publisher().Publish(ctx, "pending", wrapperspb.String("item"))
			completed <- err
		}()
		synctest.Wait()
		var sender *actor.PID
		select {
		case sender = <-admitted:
		default:
			t.Fatal("activation owner did not admit the publisher's lookup")
		}
		cancel()
		synctest.Wait()
		select {
		case err := <-completed:
			require.ErrorIs(t, err, context.Canceled)
		default:
			t.Fatal("publisher kept waiting for activation after cancellation")
		}
		require.Empty(t, admitted, "cancelled lookup must not retry activation")
		// Finish the independent activation future after its caller has left.
		system.Root.Send(sender, &cluster.ActivationResponse{Failed: true})
		synctest.Wait()
		require.Empty(t, admitted, "a late activation reply must not restart publication")
	})
}
