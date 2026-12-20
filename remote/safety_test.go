package remote

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestEndpointReader_UnimplementedRPCsDoNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	r := NewRemote(sys, Configure("127.0.0.1", 0))
	r.Start()
	defer r.Shutdown(true)

	conn, err := grpc.NewClient(sys.Address(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	client := NewRemotingClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err = client.ListProcesses(ctx, &ListProcessesRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))

	_, err = client.GetProcessDiagnostics(ctx, &GetProcessDiagnosticsRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestEndpointReader_MalformedMessageBatchReturnsErrorWithoutPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	r := NewRemote(sys, Configure("127.0.0.1", 0))
	r.Start()
	defer r.Shutdown(true)

	reader := r.edpReader

	// Nil batch and nil envelope.
	assert.Error(t, reader.onMessageBatch(nil))
	assert.Error(t, reader.onMessageBatch(&MessageBatch{Envelopes: []*MessageEnvelope{nil}}))

	// Out-of-bounds target indices.
	for _, targetIdx := range []int32{-1, 0, 5} {
		err := reader.onMessageBatch(&MessageBatch{
			TypeNames: []string{"actor.PID"},
			Targets:   nil,
			Envelopes: []*MessageEnvelope{{Target: targetIdx, TypeId: 0}},
		})
		assert.Error(t, err)
	}

	// Out-of-bounds sender indices.
	for _, senderIdx := range []int32{-1, 2} {
		err := reader.onMessageBatch(&MessageBatch{
			TypeNames: []string{"actor.PID"},
			Targets:   []string{"target-1"},
			Senders:   []*actor.PID{actor.NewPID("127.0.0.1:1234", "s1")},
			Envelopes: []*MessageEnvelope{{Target: 0, Sender: senderIdx, TypeId: 0}},
		})
		assert.Error(t, err)
	}

	// Nil sender entry with non-zero SenderRequestId must not panic.
	data, typeName, err := Serialize(&ActorPidRequest{Kind: "k", Name: "n"}, DefaultSerializerID)
	require.NoError(t, err)
	assert.NotPanics(t, func() {
		err = reader.onMessageBatch(&MessageBatch{
			TypeNames: []string{typeName},
			Targets:   []string{"nonexistent"},
			Senders:   []*actor.PID{nil},
			Envelopes: []*MessageEnvelope{{
				Target:          0,
				Sender:          1,
				SenderRequestId: 42,
				TypeId:          0,
				MessageData:     data,
			}},
		})
		assert.NoError(t, err)
	})

	// Out-of-bounds TypeId.
	for _, typeID := range []int32{-1, 1} {
		err := reader.onMessageBatch(&MessageBatch{
			TypeNames: []string{typeName},
			Targets:   []string{"target-1"},
			Envelopes: []*MessageEnvelope{{Target: 0, TypeId: typeID}},
		})
		assert.Error(t, err)
	}

	// Terminated with nil Who must not panic.
	termData, termType, err := Serialize(&actor.Terminated{Who: nil}, DefaultSerializerID)
	require.NoError(t, err)
	assert.NotPanics(t, func() {
		err = reader.onMessageBatch(&MessageBatch{
			TypeNames: []string{termType},
			Targets:   []string{"target-1"},
			Envelopes: []*MessageEnvelope{{Target: 0, TypeId: 0, MessageData: termData}},
		})
		assert.NoError(t, err)
	})
}

func TestRemote_RecoveryInterceptorsCatchPanics(t *testing.T) {
	sys := actor.NewActorSystem()
	r := NewRemote(sys, Configure("127.0.0.1", 0))

	_, err := r.unaryRecoveryInterceptor(
		context.Background(),
		nil,
		&grpc.UnaryServerInfo{FullMethod: "/remote.Remoting/Test"},
		func(context.Context, interface{}) (interface{}, error) {
			panic("unexpected unary panic")
		},
	)
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))

	err = r.streamRecoveryInterceptor(
		nil,
		nil,
		&grpc.StreamServerInfo{FullMethod: "/remote.Remoting/Receive"},
		func(interface{}, grpc.ServerStream) error {
			panic("unexpected stream panic")
		},
	)
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestActivator_UnknownKindDoesNotKillExistingChildren(t *testing.T) {
	sys := actor.NewActorSystem()
	workerProps := actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(string); ok {
			ctx.Respond("alive")
		}
	})
	r := NewRemote(sys, Configure("127.0.0.1", 0, WithKinds(NewKind("worker", workerProps))))
	r.Start()
	defer r.Shutdown(true)

	// Spawn a valid remote child actor.
	spawnResp, err := r.Spawn(sys.Address(), "worker", 2*time.Second)
	require.NoError(t, err)
	require.Equal(t, ResponseStatusCodeOK.ToInt32(), spawnResp.StatusCode)
	require.NotNil(t, spawnResp.Pid)

	// Request an unregistered kind; activator must return an error without restarting or killing its children.
	badResp, err := r.Spawn(sys.Address(), "unknown-kind", 2*time.Second)
	require.NoError(t, err)
	assert.Equal(t, ResponseStatusCodeERROR.ToInt32(), badResp.StatusCode)
	assert.Nil(t, badResp.Pid)

	// Verify the previously spawned child actor is still alive and responsive.
	res, err := sys.Root.RequestFuture(spawnResp.Pid, "ping", 2*time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, "alive", res)
}

func TestBlockList_ConcurrentAccess(t *testing.T) {
	bl := NewBlockList()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				bl.Block("m-1", "m-2")
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = bl.IsBlocked("m-1")
				_ = bl.Len()
				_ = bl.BlockedMembers()
			}
		}()
	}
	wg.Wait()
	assert.True(t, bl.IsBlocked("m-1"))
	assert.Equal(t, 2, bl.Len())
}

func TestRemote_ConcurrentRegisterAndShutdownWithActiveStream(t *testing.T) {
	sys := actor.NewActorSystem()
	r := NewRemote(sys, Configure("127.0.0.1", 0))
	r.Start()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			r.Register("k", actor.PropsFromFunc(func(actor.Context) {}))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			_ = r.GetKnownKinds()
		}
	}()
	wg.Wait()

	// Open a live Receive stream, send ConnectRequest, and shut down concurrently.
	conn, err := grpc.NewClient(sys.Address(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	client := NewRemotingClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	stream, err := client.Receive(ctx)
	require.NoError(t, err)

	err = stream.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{
						Address:  "127.0.0.1:9999",
						MemberId: "peer-1",
					},
				},
			},
		},
	})
	require.NoError(t, err)

	resp, err := stream.Recv()
	require.NoError(t, err)
	require.NotNil(t, resp.GetConnectResponse())

	// Close client side once DisconnectRequest arrives (mirrors real endpointWriter behavior).
	disconnectReceived := make(chan bool, 1)
	go func() {
		msg, recvErr := stream.Recv()
		if recvErr == nil && msg.GetDisconnectRequest() != nil {
			disconnectReceived <- true
			_ = stream.CloseSend()
			return
		}
		disconnectReceived <- false
	}()

	// Graceful shutdown while stream is open must not panic or deadlock.
	assert.NotPanics(t, func() {
		r.Shutdown(true)
		r.Shutdown(true) // idempotent second shutdown
	})

	select {
	case got := <-disconnectReceived:
		assert.True(t, got, "active stream should receive DisconnectRequest on graceful shutdown")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for DisconnectRequest")
	}
}

func TestRemote_StartWithUserServerInterceptorsDoesNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	cfg := Configure("127.0.0.1", 0, WithServerOptions(
		grpc.UnaryInterceptor(func(ctx context.Context, req interface{}, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
			return handler(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv interface{}, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			return handler(srv, ss)
		}),
	))
	r := NewRemote(sys, cfg)
	assert.NotPanics(t, func() {
		r.Start()
		r.Shutdown(true)
	})
}
