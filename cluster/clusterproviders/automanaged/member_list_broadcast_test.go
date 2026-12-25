package automanaged

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/identitylookup/disthash"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/assert"
)

func TestMemberList_Broadcast(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	provider := NewWithConfig(time.Hour, 0)
	providerReady := make(chan struct{})
	releaseDiscovery := sync.OnceFunc(func() { close(providerReady) })
	// Advertise this member through an owned discovery endpoint. Both HTTP
	// listeners and Remoting use allocated ports, so concurrent native quality
	// runs cannot collide on the default provider port 6330.
	discovery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-providerReady
		_ = json.NewEncoder(w).Encode(provider.getCurrentNode())
	}))
	t.Cleanup(discovery.Close)
	t.Cleanup(releaseDiscovery)
	provider.hosts = []string{strings.TrimPrefix(discovery.URL, "http://")}
	config := cluster.Configure("my-cluster", provider, disthash.New(), remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := cluster.New(system, config)

	// Discovery may retry after StartMember returns. Wait for our own join before broadcasting.
	joined := make(chan struct{})
	markJoined := sync.OnceFunc(func() { close(joined) })
	events := make(chan *cluster.GrainRequest, 1)
	subscription := system.EventStream.Subscribe(func(evt any) {
		switch event := evt.(type) {
		case *cluster.ClusterTopology:
			for _, member := range event.Joined {
				if member.Id == system.ID {
					markJoined()
				}
			}
		case *cluster.GrainRequest:
			events <- event
		}
	})

	c.StartMember()
	releaseDiscovery()
	defer c.Shutdown(true)
	defer system.EventStream.Unsubscribe(subscription)

	select {
	case <-joined:
	case <-time.After(5 * time.Second):
		t.Fatal("local member did not join the cluster")
	}

	c.MemberList.BroadcastEvent(&cluster.GrainRequest{MethodIndex: 0xBEEF}, true)
	select {
	case received := <-events:
		assert.Equal(t, int32(0xBEEF), received.MethodIndex)
	case <-time.After(time.Second):
		t.Fatal("local member did not receive the broadcast")
	}
}
