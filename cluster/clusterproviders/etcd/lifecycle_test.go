package etcd

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// Unused client operations deliberately have no implementation. These tests
// exercise the provider against the existing etcd client interfaces, without a service.
type lifecycleStore struct {
	clientv3.KV
	mu        sync.Mutex
	values    map[string]string
	getError  error
	deleteErr error
}

func (s *lifecycleStore) Put(_ context.Context, key, value string, _ ...clientv3.OpOption) (*clientv3.PutResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	return &clientv3.PutResponse{}, nil
}

func (s *lifecycleStore) Get(context.Context, string, ...clientv3.OpOption) (*clientv3.GetResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	response := &clientv3.GetResponse{}
	for key, value := range s.values {
		response.Kvs = append(response.Kvs, &mvccpb.KeyValue{Key: []byte(key), Value: []byte(value), Lease: 1})
	}
	return response, s.getError
}

func (s *lifecycleStore) Delete(_ context.Context, key string, _ ...clientv3.OpOption) (*clientv3.DeleteResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleteErr != nil {
		return nil, s.deleteErr
	}
	delete(s.values, key)
	return &clientv3.DeleteResponse{}, nil
}

type lifecycleLease struct {
	clientv3.Lease
	started chan context.Context
}

func (*lifecycleLease) Grant(context.Context, int64) (*clientv3.LeaseGrantResponse, error) {
	return &clientv3.LeaseGrantResponse{ID: 1}, nil
}

func (l *lifecycleLease) KeepAlive(ctx context.Context, _ clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error) {
	l.started <- ctx
	// The consumer must honor context cancellation even without another response.
	return make(chan *clientv3.LeaseKeepAliveResponse), nil
}

type lifecycleWatcher struct {
	clientv3.Watcher
	started chan context.Context
}

func (w *lifecycleWatcher) Watch(ctx context.Context, _ string, _ ...clientv3.OpOption) clientv3.WatchChan {
	w.started <- ctx
	return make(chan clientv3.WatchResponse)
}

func lifecycleContext(t *testing.T, started <-chan context.Context) context.Context {
	t.Helper()
	select {
	case ctx := <-started:
		return ctx
	case <-time.After(5 * time.Second):
		t.Fatal("provider did not start background operation")
		return nil
	}
}

func TestShutdownJoinsBackgroundWorkDespiteDeregistrationFailure(t *testing.T) {
	deleteErr := errors.New("delete unavailable")
	store := &lifecycleStore{values: map[string]string{}, deleteErr: deleteErr}
	lease := &lifecycleLease{started: make(chan context.Context, 1)}
	watcher := &lifecycleWatcher{started: make(chan context.Context, 1)}
	// This client is caller-owned. Closing it would reach unimplemented client
	// resources; the provider owns only the contexts it creates on these interfaces.
	client := &clientv3.Client{KV: store, Lease: lease, Watcher: watcher}
	p, err := NewWithConfig("/lifecycle", clientv3.Config{}, WithEtcdClient(client))
	require.NoError(t, err)
	c := newClusterForTest("shutdown", "127.0.0.1:8000", p)
	require.NoError(t, p.StartMember(c))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	watchContext := lifecycleContext(t, watcher.started)
	keepaliveContext := lifecycleContext(t, lease.started)
	done := make(chan error, 1)
	go func() { done <- p.Shutdown(true) }()
	select {
	case err := <-done:
		require.ErrorIs(t, err, deleteErr)
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not release background work")
	}
	require.ErrorIs(t, watchContext.Err(), context.Canceled)
	require.ErrorIs(t, keepaliveContext.Err(), context.Canceled)
	require.ErrorIs(t, p.Shutdown(true), deleteErr)
	require.ErrorIs(t, p.StartMember(c), context.Canceled)
}

func TestFailedStartupRemovesPartialRegistration(t *testing.T) {
	fetchErr := errors.New("list unavailable")
	store := &lifecycleStore{values: map[string]string{}, getError: fetchErr}
	client := &clientv3.Client{KV: store, Lease: &lifecycleLease{}}
	p, err := NewWithConfig("/lifecycle", clientv3.Config{}, WithEtcdClient(client))
	require.NoError(t, err)
	c := newClusterForTest("partial", "127.0.0.1:8000", p)
	require.ErrorIs(t, p.StartMember(c), fetchErr)
	require.Empty(t, store.values)
	require.NoError(t, p.Shutdown(true))
}

func TestClientShutdownPreservesRegistrations(t *testing.T) {
	store := &lifecycleStore{values: map[string]string{}}
	watcher := &lifecycleWatcher{started: make(chan context.Context, 1)}
	client := &clientv3.Client{KV: store, Watcher: watcher}
	p, err := NewWithConfig("/lifecycle", clientv3.Config{}, WithEtcdClient(client))
	require.NoError(t, err)
	c := newClusterForTest("client", "127.0.0.1:8000", p)
	require.NoError(t, p.StartClient(c))
	t.Cleanup(func() { _ = p.Shutdown(true) })
	watchContext := lifecycleContext(t, watcher.started)
	// Use the client's own key to catch accidental member deregistration.
	store.mu.Lock()
	store.values[p.getEtcdKey()] = "another owner's registration"
	store.mu.Unlock()
	require.NoError(t, p.Shutdown(true))
	require.ErrorIs(t, watchContext.Err(), context.Canceled)
	require.Equal(t, "another owner's registration", store.values[p.getEtcdKey()])
}

func TestShutdownClosesProviderOwnedClientBeforeStart(t *testing.T) {
	p, err := NewWithConfig("/lifecycle", clientv3.Config{Endpoints: []string{"127.0.0.1:1"}})
	require.NoError(t, err)
	require.NoError(t, p.Shutdown(true))
	require.ErrorIs(t, p.client.Ctx().Err(), context.Canceled)
}
