package disthash

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/test"
	"github.com/asynkron/protoactor-go/remote"
)

func BenchmarkPlacementLookup(b *testing.B) {
	system := actor.NewActorSystem()
	provider := test.NewTestProvider(test.NewInMemAgent())
	kind := cluster.NewKind("worker", actor.PropsFromFunc(func(actor.Context) {}))
	c := cluster.New(system, cluster.Configure("bench", provider, New(), remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")), cluster.WithKinds(kind)))
	c.StartMember()
	b.Cleanup(func() { c.Shutdown(true) })
	pid := c.Get("one", "worker")
	if pid == nil {
		b.Fatal("activation failed")
	}
	b.ReportAllocs()
	for b.Loop() {
		if !pid.Equal(c.Get("one", "worker")) {
			b.Fatal("activation changed")
		}
	}
}
