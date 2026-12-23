package automanaged

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
)

func lifecycleCluster(p *AutoManagedProvider) *cluster.Cluster {
	system := actor.NewActorSystem()
	config := cluster.Configure("lifecycle", p, nil, remote.Configure("127.0.0.1", 8000))
	c := cluster.New(system, config)
	system.ProcessRegistry.Address = "127.0.0.1:8000"
	c.Remote = remote.NewRemote(system, config.RemoteConfig)
	return c
}

func TestClientShutdownCancelsHealthRequestWithoutServer(t *testing.T) {
	started, cancelled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(cancelled)
	}))
	t.Cleanup(server.Close)
	p := NewWithConfig(time.Hour, 0, strings.TrimPrefix(server.URL, "http://"))
	require.NoError(t, p.StartClient(lifecycleCluster(p)))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("health query did not start")
	}
	require.NoError(t, p.Shutdown(true))
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("health query was not cancelled")
	}
	require.NoError(t, p.Shutdown(true))
}

func TestMemberShutdownClosesListener(t *testing.T) {
	p := NewWithConfig(time.Hour, 0)
	require.NoError(t, p.StartMember(lifecycleCluster(p)))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	listener := p.activeProvider.Listener
	require.NoError(t, p.Shutdown(true))
	accepted := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if conn != nil {
			_ = conn.Close()
		}
		accepted <- err
	}()
	select {
	case err := <-accepted:
		require.Error(t, err, "the provider-owned listener must be closed when shutdown returns")
	case <-time.After(5 * time.Second):
		t.Fatal("listener remained open after shutdown")
	}
	require.Error(t, p.StartMember(lifecycleCluster(p)))
}
