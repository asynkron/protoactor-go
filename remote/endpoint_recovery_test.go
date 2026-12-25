package remote

import (
	"context"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Only the failure and receive ordering are injected. Handshakes, serialization,
// transport cancellation, endpoint actors and replacement delivery are real.
type interruptedWriterStream struct {
	grpc.ClientStream
	fail          *atomic.Bool
	handshakeRead bool
	receiveDone   chan struct{}
}

// SendMsg fails one batch while leaving gRPC responsible for transport cleanup.
func (s *interruptedWriterStream) SendMsg(message interface{}) error {
	if remoteMessage, ok := message.(*RemoteMessage); ok && remoteMessage.GetMessageBatch() != nil && s.fail.CompareAndSwap(true, false) {
		return status.Error(codes.Unavailable, "injected batch send failure")
	}
	return s.ClientStream.SendMsg(message)
}

// RecvMsg allows negotiation, then waits for local stream cancellation.
func (s *interruptedWriterStream) RecvMsg(message interface{}) error {
	if !s.handshakeRead {
		s.handshakeRead = true
		return s.ClientStream.RecvMsg(message)
	}
	// Make local cancellation win over receive-side endpoint termination.
	<-s.Context().Done()
	defer close(s.receiveDone)
	return s.ClientStream.RecvMsg(message)
}

// TestEndpointSendFailureRetiresOwnerAndReconnects protects recovery when send
// failure precedes receive cancellation, including late events after restart.
func TestEndpointSendFailureRetiresOwnerAndReconnects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var fail, intercepted atomic.Bool
	type transport struct {
		conn   *grpc.ClientConn
		stream *interruptedWriterStream
	}
	transports := make(chan transport, 1)
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	client := NewRemote(system, Configure("127.0.0.1", 0, WithDialOptions(
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStreamInterceptor(func(ctx context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			stream, err := streamer(ctx, desc, conn, method, opts...)
			if err != nil || !intercepted.CompareAndSwap(false, true) {
				return stream, err
			}
			interrupted := &interruptedWriterStream{ClientStream: stream, fail: &fail, receiveDone: make(chan struct{})}
			transports <- transport{conn: conn, stream: interrupted}
			return interrupted, nil
		}),
	)))
	client.Start()
	defer client.Shutdown(true)

	observed := make(chan string, 16)
	echo := func(version string) *actor.Props {
		return actor.PropsFromFunc(func(actorCtx actor.Context) {
			if message, ok := actorCtx.Message().(*wrapperspb.StringValue); ok {
				select {
				case observed <- message.Value:
				case <-ctx.Done():
					return
				}
				actorCtx.Respond(wrapperspb.String(version + ":" + message.Value))
			}
		})
	}
	peerSystem := actor.NewActorSystem()
	t.Cleanup(peerSystem.Shutdown)
	peer := NewRemote(peerSystem, Configure("127.0.0.1", 0))
	peer.Start()
	peerStopped := false
	defer func() {
		if !peerStopped {
			peer.Shutdown(false)
		}
	}()
	target, err := peerSystem.Root.SpawnNamed(echo("original"), "echo")
	require.NoError(t, err)
	// Keep the client's process cache separate from the server's local PID.
	target = actor.NewPID(peerSystem.Address(), target.Id)
	request := func(value, expected string) {
		t.Helper()
		response, err := system.Root.RequestFuture(target, wrapperspb.String(value), 5*time.Second).Result()
		require.NoError(t, err)
		require.True(t, proto.Equal(wrapperspb.String(expected), response.(proto.Message)))
	}
	request("initial", "original:initial")
	var original transport
	select {
	case original = <-transports:
	case <-ctx.Done():
		t.Fatal("original transport was not established")
	}
	entry, ok := client.edpManager.connections.Load(target.Address)
	require.True(t, ok)
	retired := entry.(*endpointLazy)
	endpoint := retired.Get()

	ready := make(chan struct{})
	terminations := make(chan *actor.Terminated, 3)
	watcher := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		switch message := ctx.Message().(type) {
		case *actor.Started:
			ctx.Watch(target)
			ctx.Watch(endpoint.writer)
			ctx.Watch(endpoint.watcher)
			close(ready)
		case *actor.Terminated:
			terminations <- message
		}
	}))
	defer system.Root.Stop(watcher)
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("watch registrations did not complete")
	}
	// The reply is a barrier for the Watch queued on the same writer.
	request("watch-barrier", "original:watch-barrier")
	fail.Store(true)
	failed := system.Root.RequestFuture(target, wrapperspb.String("ambiguous"), time.Second)
	select {
	case <-original.stream.receiveDone:
	case <-ctx.Done():
		t.Fatal("failed send did not cancel its receive stream")
	}
	_, cached := client.edpManager.connections.Load(target.Address)
	require.False(t, cached, "send failure must retire the cached writer even when receive observes local cancellation")
	pending := map[string]bool{target.String(): true, endpoint.writer.String(): true, endpoint.watcher.String(): true}
	for len(pending) > 0 {
		select {
		case terminated := <-terminations:
			require.True(t, pending[terminated.Who.String()], "unexpected or duplicate termination for %v", terminated.Who)
			delete(pending, terminated.Who.String())
			if proto.Equal(target, terminated.Who) {
				require.Equal(t, actor.TerminatedReason_AddressTerminated, terminated.Why)
			} else {
				require.True(t, proto.Equal(endpoint.writer, terminated.Who) || proto.Equal(endpoint.watcher, terminated.Who))
			}
		case <-ctx.Done():
			t.Fatal("failed endpoint left its writer, watcher or remote watch alive")
		}
	}
	require.Equal(t, connectivity.Shutdown, original.conn.GetState())
	_, err = failed.Result()
	require.ErrorIs(t, err, actor.ErrTimeout, "an ambiguous send has no reliable negative acknowledgement")
	client.edpManager.peersMu.RLock()
	oldPeers := len(client.edpManager.peers[peerSystem.ID])
	client.edpManager.peersMu.RUnlock()
	require.Zero(t, oldPeers)

	host, portText, err := net.SplitHostPort(target.Address)
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	peer.Shutdown(false)
	peerStopped = true
	replacementSystem := actor.NewActorSystem()
	t.Cleanup(replacementSystem.Shutdown)
	replacement := NewRemote(replacementSystem, Configure(host, port))
	replacement.Start()
	defer replacement.Shutdown(true)
	_, err = replacementSystem.Root.SpawnNamed(echo("replacement"), "echo")
	require.NoError(t, err)
	request("replacement", "replacement:replacement")
	healthy, ok := client.edpManager.connections.Load(target.Address)
	require.True(t, ok)

	// Deliberately deliver old send/receive notifications after the new endpoint
	// is healthy. They must not remove it or its new peer identity index.
	system.EventStream.Publish(&EndpointTerminatedEvent{Address: target.Address, endpoint: retired})
	system.EventStream.Publish(&EndpointConnectedEvent{Address: target.Address, endpoint: retired})
	system.EventStream.Publish(&EndpointTerminatedEvent{Address: target.Address, endpoint: retired})
	current, ok := client.edpManager.connections.Load(target.Address)
	require.True(t, ok, "late transport failure must not evict the healthy replacement")
	require.Same(t, healthy, current, "late transport failure must not force another connection")
	request("after-stale-events", "replacement:after-stale-events")
	client.edpManager.peersMu.RLock()
	newPeers := len(client.edpManager.peers[replacementSystem.ID])
	client.edpManager.peersMu.RUnlock()
	require.Equal(t, 1, newPeers)

	// Address-only events retain their administrative/member-removal meaning.
	system.EventStream.Publish(&EndpointTerminatedEvent{Address: target.Address})
	request("after-explicit-termination", "replacement:after-explicit-termination")
	// Each successful request replied after recording its payload.
	for len(observed) > 0 {
		require.NotEqual(t, "ambiguous", <-observed, "the failed batch must not be replayed on a replacement")
	}
}

// TestRemoteShutdownCancelsPendingConnection observes cancellation and completion
// while a real gRPC connection attempt is blocked in its dialer.
func TestRemoteShutdownCancelsPendingConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dialStarted := make(chan context.Context, 1)
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	config := Configure("127.0.0.1", 0, WithHandshakeTimeout(time.Minute), WithDialOptions(
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			select {
			case dialStarted <- ctx:
			default:
			}
			<-ctx.Done()
			return nil, ctx.Err()
		}),
	))
	config.MaxRetryCount = 100
	remote := NewRemote(system, config)
	remote.Start()
	defer remote.Shutdown(false)
	system.Root.Send(actor.NewPID("127.0.0.1:1", "unreachable"), wrapperspb.String("pending"))
	var dialContext context.Context
	select {
	case dialContext = <-dialStarted:
	case <-ctx.Done():
		t.Fatal("connection attempt never started")
	}
	shutdownDone := make(chan struct{})
	go func() {
		remote.Shutdown(true)
		close(shutdownDone)
	}()
	select {
	case <-shutdownDone:
	case <-ctx.Done():
		t.Fatal("shutdown did not cancel and join the pending connection attempt")
	}
	require.Error(t, dialContext.Err(), "shutdown must release the pending transport")
}
