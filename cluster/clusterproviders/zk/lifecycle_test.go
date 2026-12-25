package zk

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/go-zookeeper/zk"
	"github.com/stretchr/testify/require"
)

type lifecycleConnection struct {
	zkConn
	mu          sync.Mutex
	value       []byte
	deleteErr   error
	blockDelete bool
	watching    chan struct{}
	closed      chan struct{}
	watchOnce   sync.Once
	closeOnce   sync.Once
}

func (*lifecycleConnection) Exists(string) (bool, *zk.Stat, error) {
	return true, &zk.Stat{}, nil
}

func (c *lifecycleConnection) CreateProtectedEphemeralSequential(_ string, value []byte, _ []zk.ACL) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value = append([]byte(nil), value...)
	return "/proto/lifecycle/actor-0000000001", nil
}

func (c *lifecycleConnection) Children(string) ([]string, *zk.Stat, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.value == nil {
		return nil, &zk.Stat{}, nil
	}
	return []string{"actor-0000000001"}, &zk.Stat{Cversion: 1, NumChildren: 1}, nil
}

func (c *lifecycleConnection) Get(string) ([]byte, *zk.Stat, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.value...), &zk.Stat{}, nil
}

func (c *lifecycleConnection) ChildrenW(path string) ([]string, *zk.Stat, <-chan zk.Event, error) {
	children, stat, err := c.Children(path)
	c.watchOnce.Do(func() { close(c.watching) })
	return children, stat, make(chan zk.Event), err
}

func (c *lifecycleConnection) Delete(string, int32) error {
	if c.blockDelete {
		<-c.closed // Like the SDK, a stalled request is interrupted by Close.
	}
	return c.deleteErr
}

func (c *lifecycleConnection) Close() { c.closeOnce.Do(func() { close(c.closed) }) }

func TestShutdownReleasesWatchAndConnection(t *testing.T) {
	deleteErr := errors.New("delete unavailable")
	for _, scenario := range []struct {
		name        string
		deleteErr   error
		blockDelete bool
	}{
		{name: "delete failure", deleteErr: deleteErr},
		{name: "stalled SDK request", deleteErr: zk.ErrConnectionClosed, blockDelete: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			conn := &lifecycleConnection{
				deleteErr: scenario.deleteErr, blockDelete: scenario.blockDelete,
				watching: make(chan struct{}), closed: make(chan struct{}),
			}
			ctx, cancel := context.WithCancel(context.Background())
			p := &Provider{
				ctx: ctx, cancel: cancel, conn: conn, baseKey: "/proto",
				members: map[string]*Node{}, roleChangedChan: make(chan RoleType, 1),
				sessionTimeout: time.Millisecond,
			}
			system := actor.NewActorSystem()
			config := cluster.Configure("lifecycle", p, nil, remote.Configure("127.0.0.1", 8000, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
			c := cluster.New(system, config)
			system.ProcessRegistry.Address = "127.0.0.1:8000"

			require.NoError(t, p.StartMember(c))
			t.Cleanup(func() { _ = p.Shutdown(true) })
			select {
			case <-conn.watching:
			case <-time.After(5 * time.Second):
				t.Fatal("watch did not start")
			}
			done := make(chan error, 1)
			go func() { done <- p.Shutdown(true) }()
			select {
			case err := <-done:
				require.ErrorIs(t, err, scenario.deleteErr)
			case <-time.After(5 * time.Second):
				t.Fatal("shutdown did not release its SDK request, watch and notification loop")
			}
			select {
			case <-conn.closed:
			default:
				t.Fatal("provider-owned connection remained open after delete failure")
			}
			require.False(t, p.IsLeader())
			require.ErrorIs(t, p.Shutdown(true), scenario.deleteErr)
			require.ErrorIs(t, p.StartMember(c), context.Canceled)
		})
	}
}
