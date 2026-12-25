package disthash

import (
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/test"
	"github.com/asynkron/protoactor-go/remote"
)

func TestPlacementActorTermination(t *testing.T) {
	system := actor.NewActorSystem()
	provider := test.NewTestProvider(test.NewInMemAgent())
	kind := cluster.NewKind("worker", actor.PropsFromFunc(func(actor.Context) {}))
	config := cluster.Configure("termination-test", provider, New(), remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")), cluster.WithKinds(kind))
	c := cluster.New(system, config)
	c.StartMember()
	t.Cleanup(func() { c.Shutdown(true) })

	host, portText, err := net.SplitHostPort(system.Address())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	c.MemberList.UpdateClusterTopology(cluster.Members{{Id: system.ID, Host: host, Port: int32(port), Kinds: []string{"worker"}}})

	events := make(chan *cluster.ActivationTerminated, 2)
	sub := system.EventStream.Subscribe(func(event interface{}) {
		if terminated, ok := event.(*cluster.ActivationTerminated); ok {
			events <- terminated
		}
	})
	t.Cleanup(func() { system.EventStream.Unsubscribe(sub) })

	placement := newPlacementActor(c, newPartitionManager(c))
	identity := cluster.NewClusterIdentity("one", "worker")
	pid := actor.NewPID(system.Address(), "activation")
	placement.track(identity.AsKey(), identity, pid)
	activatedKind := c.GetClusterKind("worker")
	activatedKind.Inc()

	// A different member can have an identically named actor.
	placement.onTerminated(&actor.Terminated{Who: actor.NewPID("other", "activation")})
	// Router children are not activation entries and must not affect one.
	placement.onTerminated(&actor.Terminated{Who: actor.NewPID(system.Address(), "activation/router")})
	if len(placement.actors) != 1 || activatedKind.Count() != 1 {
		t.Fatal("untracked child changed the tracked activation")
	}
	select {
	case event := <-events:
		t.Fatalf("untracked child broadcast a termination: %v", event)
	default:
	}

	placement.onTerminated(&actor.Terminated{Who: pid})
	if len(placement.actors) != 0 || len(placement.pidToKey) != 0 || activatedKind.Count() != 0 {
		t.Fatal("tracked activation was not cleaned up")
	}
	select {
	case event := <-events:
		if event.Pid != pid || event.ClusterIdentity != identity {
			t.Fatalf("unexpected termination event: %v", event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("tracked activation termination was not broadcast")
	}
}
