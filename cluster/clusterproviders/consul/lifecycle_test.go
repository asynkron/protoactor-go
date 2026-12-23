package consul

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/consul/api"
	"github.com/stretchr/testify/require"
)

func awaitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("provider lifecycle operation did not complete")
	}
}

func TestMemberShutdownReleasesWatchAndRegistration(t *testing.T) {
	var mu sync.Mutex
	services := map[string]*api.AgentServiceRegistration{}
	watchStarted, watchCancelled := make(chan struct{}), make(chan struct{})
	var watchOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/agent/service/register":
			var registration api.AgentServiceRegistration
			if err := json.NewDecoder(r.Body).Decode(&registration); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			services[registration.ID] = &registration
			mu.Unlock()
		case strings.HasPrefix(r.URL.Path, "/v1/agent/service/deregister/"):
			mu.Lock()
			delete(services, strings.TrimPrefix(r.URL.Path, "/v1/agent/service/deregister/"))
			mu.Unlock()
		case r.URL.Path == "/v1/agent/services":
			mu.Lock()
			defer mu.Unlock()
			_ = json.NewEncoder(w).Encode(services)
		case strings.HasPrefix(r.URL.Path, "/v1/health/service/"):
			watchOnce.Do(func() { close(watchStarted) })
			<-r.Context().Done()
			close(watchCancelled)
		case strings.HasPrefix(r.URL.Path, "/v1/agent/check/update/"):
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	p, err := NewWithConfig(&api.Config{Address: server.URL}, WithRefreshTTL(time.Hour))
	require.NoError(t, err)
	c := newClusterForTest("lifecycle", "127.0.0.1:8000", p)
	require.NoError(t, p.StartMember(c))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	awaitSignal(t, watchStarted)
	registered, err := p.client.Agent().Services()
	require.NoError(t, err)
	require.Contains(t, registered, c.ActorSystem.ID)
	require.NoError(t, p.Shutdown(true))
	awaitSignal(t, watchCancelled)
	require.NoError(t, p.Shutdown(true))
	require.ErrorIs(t, p.StartMember(c), ErrProviderShuttingDown)
	registered, err = p.client.Agent().Services()
	require.NoError(t, err)
	require.Empty(t, registered)
}

func TestShutdownCancelsPartialRegistration(t *testing.T) {
	started, cancelled := make(chan struct{}), make(chan struct{})
	deregistered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/agent/service/register" {
			var registration api.AgentServiceRegistration
			if err := json.NewDecoder(r.Body).Decode(&registration); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			close(started)
			<-r.Context().Done()
			close(cancelled)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/agent/service/deregister/") {
			close(deregistered)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	p, err := NewWithConfig(&api.Config{Address: server.URL})
	require.NoError(t, err)
	c := newClusterForTest("partial", "127.0.0.1:8000", p)
	require.NoError(t, p.StartMember(c))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	awaitSignal(t, started)
	require.NoError(t, p.Shutdown(true))
	awaitSignal(t, cancelled)
	awaitSignal(t, deregistered)
}

func TestClientShutdownCancelsHealthQuery(t *testing.T) {
	started, cancelled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/health/service/") {
			http.Error(w, "client must only query health", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("index") == "" {
			w.Header().Set("X-Consul-Index", "1")
			_, _ = w.Write([]byte("[]"))
			return
		}
		close(started)
		<-r.Context().Done()
		close(cancelled)
	}))
	t.Cleanup(server.Close)
	p, err := NewWithConfig(&api.Config{Address: server.URL})
	require.NoError(t, err)
	c := newClusterForTest("client", "127.0.0.1:8000", p)
	require.NoError(t, p.StartClient(c))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	awaitSignal(t, started)
	require.NoError(t, p.Shutdown(true))
	awaitSignal(t, cancelled)
}
