package automanaged

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
)

func lifecycleCluster(p *AutoManagedProvider) *cluster.Cluster {
	system := actor.NewActorSystem()
	config := cluster.Configure("lifecycle", p, nil, remote.Configure("127.0.0.1", 8000, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	c := cluster.New(system, config)
	system.ProcessRegistry.Address = "127.0.0.1:8000"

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
	port := listener.Addr().(*net.TCPAddr).Port
	client := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/_health", port))
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusOK, response.StatusCode)

	require.NoError(t, p.Shutdown(true))
	require.NoError(t, p.Shutdown(true))
	requireClosedListener(t, listener)
	require.Error(t, p.StartMember(lifecycleCluster(p)))
}

func TestMemberShutdownBeforeServingClosesListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	p := NewWithConfig(time.Hour, 0)
	p.activeProvider = echo.New()
	p.activeProvider.Listener = listener
	t.Cleanup(func() { _ = p.Shutdown(true) })

	require.NoError(t, p.Shutdown(true))
	require.NoError(t, p.Shutdown(true))
	requireClosedListener(t, listener)
}

func TestMemberShutdownWhileAcceptIsReturning(t *testing.T) {
	for _, test := range []struct {
		name     string
		closeErr error
	}{
		{name: "successful close"},
		{name: "server close error", closeErr: errors.New("server listener close failed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				listener := &delayedCloseListener{
					accepting:     make(chan struct{}),
					releaseAccept: make(chan struct{}),
					closeErr:      test.closeErr,
				}
				p := NewWithConfig(time.Hour, 0)
				p.activeProvider = echo.New()
				p.activeProvider.Listener = listener
				p.serverDone = make(chan struct{})
				serveErr := make(chan error, 1)
				go func() {
					defer close(p.serverDone)
					serveErr <- p.activeProvider.Server.Serve(listener)
				}()
				// Accept begins only after http.Server has registered its listener.
				<-listener.accepting
				shutdownErr := make(chan error, 1)
				go func() { shutdownErr <- p.Shutdown(true) }()
				// Keep the listener registered until Shutdown has attempted cleanup
				// and is waiting for Serve to finish, then let Accept report closure.
				synctest.Wait()
				close(listener.releaseAccept)
				require.ErrorIs(t, <-shutdownErr, test.closeErr)
				require.ErrorIs(t, <-serveErr, http.ErrServerClosed)
				require.NoError(t, p.Shutdown(true))
			})
		})
	}
}

func TestMemberShutdownReportsListenerCloseError(t *testing.T) {
	closeErr := errors.New("listener close failed")
	p := NewWithConfig(time.Hour, 0)
	p.activeProvider = echo.New()
	p.activeProvider.Listener = &delayedCloseListener{closeErr: closeErr}
	require.ErrorIs(t, p.Shutdown(true), closeErr)
}

// delayedCloseListener lets a test hold Serve inside Accept after Close. A real
// listener can likewise be closed before its blocked Accept has returned.
type delayedCloseListener struct {
	accepting     chan struct{}
	releaseAccept chan struct{}
	closed        bool
	closeErr      error
}

func (l *delayedCloseListener) Accept() (net.Conn, error) {
	close(l.accepting)
	<-l.releaseAccept
	return nil, net.ErrClosed
}

func (l *delayedCloseListener) Close() error {
	if l.closed {
		return net.ErrClosed
	}
	l.closed = true
	return l.closeErr
}

func (*delayedCloseListener) Addr() net.Addr { return &net.TCPAddr{} }

func requireClosedListener(t *testing.T, listener net.Listener) {
	t.Helper()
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
		require.ErrorIs(t, err, net.ErrClosed, "the provider-owned listener must be closed when shutdown returns")
	case <-time.After(5 * time.Second):
		t.Fatal("listener remained open after shutdown")
	}
}

func TestMemberStartReportsOccupiedHealthPort(t *testing.T) {
	// Match the provider's wildcard bind: Windows can allow a wildcard listener
	// alongside a listener bound only to the IPv4 loopback interface.
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	p := NewWithConfig(time.Hour, port)
	t.Cleanup(func() { _ = p.Shutdown(true) })

	err = p.StartMember(lifecycleCluster(p))
	var listenErr *net.OpError
	require.ErrorAs(t, err, &listenErr)
	require.Equal(t, "listen", listenErr.Op)
	require.ErrorContains(t, p.GetHealthStatus(), err.Error())
	require.ErrorIs(t, p.ctx.Err(), context.Canceled, "failed startup must release its initialization context")
	require.NoError(t, p.Shutdown(true))
	require.NoError(t, p.Shutdown(true))
}
