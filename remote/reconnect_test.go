package remote

import (
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// TestRemoteReconnectAfterServerRestart verifies request/reply after graceful
// and abrupt disconnects with a replacement server binding the same address.
func TestRemoteReconnectAfterServerRestart(t *testing.T) {
	for _, graceful := range []bool{true, false} {
		t.Run(strconv.FormatBool(graceful), func(t *testing.T) {
			testRemoteReconnectAfterServerRestart(t, graceful)
		})
	}
}

func testRemoteReconnectAfterServerRestart(t *testing.T, graceful bool) {
	systemA := actor.NewActorSystem()
	remoteA := NewRemote(systemA, Configure("127.0.0.1", 0))
	remoteA.Start()
	defer remoteA.Shutdown(true)

	// initial remote node
	systemB := actor.NewActorSystem()
	remoteB := NewRemote(systemB, Configure("127.0.0.1", 0))
	remoteB.Start()
	stoppedB := false
	t.Cleanup(func() {
		if !stoppedB {
			remoteB.Shutdown(true)
		}
	})
	host, portText, err := net.SplitHostPort(systemB.Address())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	disconnected := make(chan struct{})
	var disconnectOnce sync.Once
	subscription := systemA.EventStream.Subscribe(func(event interface{}) {
		if terminated, ok := event.(*EndpointTerminatedEvent); ok && terminated.Address == systemB.Address() {
			disconnectOnce.Do(func() { close(disconnected) })
		}
	})
	defer systemA.EventStream.Unsubscribe(subscription)

	props := actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(*emptypb.Empty); ok {
			ctx.Respond(&emptypb.Empty{})
		}
	})
	pid1, err := systemB.Root.SpawnNamed(props, "echo1")
	require.NoError(t, err)

	fut := systemA.Root.RequestFuture(pid1, &emptypb.Empty{}, 10*time.Second)
	_, err = fut.Result()
	require.NoError(t, err)

	remoteB.Shutdown(graceful)
	stoppedB = true
	select {
	case <-disconnected:
	case <-time.After(10 * time.Second):
		t.Fatal("original endpoint did not disconnect")
	}

	// bring up a new remote node
	systemB2 := actor.NewActorSystem()
	remoteB2 := NewRemote(systemB2, Configure(host, port))
	remoteB2.Start()
	defer remoteB2.Shutdown(true)

	pid2, err := systemB2.Root.SpawnNamed(props, "echo2")
	require.NoError(t, err)

	fut = systemA.Root.RequestFuture(pid2, &emptypb.Empty{}, 10*time.Second)
	_, err = fut.Result()
	require.NoError(t, err)
}
