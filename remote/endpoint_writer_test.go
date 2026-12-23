package remote

import (
	"context"
	"errors"
	"io"
	"net"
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
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

type writerTestServer struct {
	UnimplementedRemotingServer
	receive func(Remoting_ReceiveServer) error
}

// Receive delegates to the scenario's peer behavior.
func (s *writerTestServer) Receive(stream Remoting_ReceiveServer) error {
	return s.receive(stream)
}

type failingWriterSendStream struct{ grpc.ClientStream }

// SendMsg injects a handshake write failure without replacing gRPC cleanup.
func (*failingWriterSendStream) SendMsg(interface{}) error {
	return status.Error(codes.Unavailable, "connect send failed")
}

func TestEndpointWriterConnectionOwnership(t *testing.T) {
	for _, phase := range []string{"create stream", "send handshake", "receive handshake", "invalid handshake"} {
		t.Run(phase, func(t *testing.T) {
			// The deadline only bounds a hung harness; assertions use gRPC closure
			// and actual transport delivery, with no sleeps or latency thresholds.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			t.Cleanup(cancel)
			listener := bufconn.Listen(1024 * 1024)
			t.Cleanup(func() { _ = listener.Close() })
			var failing atomic.Bool
			failing.Store(true)
			batches := make(chan *MessageBatch, 1)
			server := grpc.NewServer()
			RegisterRemotingServer(server, &writerTestServer{receive: func(stream Remoting_ReceiveServer) error {
				if _, err := stream.Recv(); err != nil {
					return err
				}
				if failing.Load() {
					switch phase {
					case "receive handshake":
						return status.Error(codes.Unavailable, "handshake rejected")
					case "invalid handshake":
						if err := stream.Send(&RemoteMessage{MessageType: &RemoteMessage_DisconnectRequest{DisconnectRequest: &DisconnectRequest{}}}); err != nil {
							return err
						}
						<-stream.Context().Done()
						return stream.Context().Err()
					}
				}
				if err := stream.Send(&RemoteMessage{MessageType: &RemoteMessage_ConnectResponse{ConnectResponse: &ConnectResponse{}}}); err != nil {
					return err
				}
				for {
					message, err := stream.Recv()
					if errors.Is(err, io.EOF) {
						return nil
					}
					if err != nil {
						return err
					}
					select {
					case batches <- message.GetMessageBatch():
					case <-stream.Context().Done():
						return stream.Context().Err()
					}
				}
			}})
			serverDone := make(chan struct{})
			go func() {
				defer close(serverDone)
				_ = server.Serve(listener)
			}()
			t.Cleanup(func() {
				server.Stop()
				<-serverDone
			})

			var attemptConn *grpc.ClientConn
			var attemptStream grpc.ClientStream
			config := Configure("localhost", 0, WithDialOptions(
				grpc.WithTransportCredentials(insecure.NewCredentials()),
				grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
					return listener.DialContext(ctx)
				}),
				grpc.WithStreamInterceptor(func(_ context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
					attemptConn = conn
					// Ensure a regression cannot leave the test's transport behind.
					t.Cleanup(func() { _ = conn.Close() })
					if failing.Load() && phase == "create stream" {
						return nil, status.Error(codes.Unavailable, "stream creation failed")
					}
					stream, err := streamer(ctx, desc, conn, method, opts...)
					attemptStream = stream
					if err == nil && failing.Load() && phase == "send handshake" {
						return &failingWriterSendStream{ClientStream: stream}, nil
					}
					return stream, err
				}),
			))
			system := actor.NewActorSystem()
			writer := &endpointWriter{remote: NewRemote(system, config), config: config, address: "passthrough:///writer-test"}
			for attempt := 0; attempt < 2; attempt++ {
				require.Error(t, writer.initializeInternal())
				require.NotNil(t, attemptConn)
				require.Equal(t, connectivity.Shutdown, attemptConn.GetState(), "each failed attempt must close its own connection before retry")
				if attemptStream != nil {
					select {
					case <-attemptStream.Context().Done():
					case <-ctx.Done():
						t.Fatal("failed handshake left a stream running")
					}
				}
			}

			failing.Store(false)
			require.NoError(t, writer.initializeInternal())
			// Drive the real actor lifecycle and batching after failed attempts.
			props := actor.PropsFromFunc(func(ctx actor.Context) {
				if _, started := ctx.Message().(*actor.Started); !started {
					writer.Receive(ctx)
				}
			}, actor.WithDispatcher(actor.NewSynchronizedDispatcher(100)))
			pid := system.Root.Spawn(props)
			t.Cleanup(func() { system.Root.Stop(pid) })
			payload := actor.NewPID("payload", "after-retry")
			system.Root.Send(pid, []interface{}{&remoteDeliver{message: payload, target: actor.NewPID("remote", "target"), serializerID: 0}})
			select {
			case batch := <-batches:
				require.Len(t, batch.Envelopes, 1)
				decoded := &actor.PID{}
				require.NoError(t, proto.Unmarshal(batch.Envelopes[0].MessageData, decoded))
				require.True(t, proto.Equal(payload, decoded))
			case <-ctx.Done():
				t.Fatal("established connection did not deliver the batch")
			}
			if phase == "send handshake" || phase == "invalid handshake" {
				// Restarting and Stopped share cleanup but enter through distinct events.
				system.Root.Send(pid, &actor.Restarting{})
			} else {
				system.Root.Stop(pid)
			}
			require.Equal(t, connectivity.Shutdown, attemptConn.GetState())
			select {
			case <-attemptStream.Context().Done():
			case <-ctx.Done():
				t.Fatal("writer lifecycle left the established stream running")
			}
		})
	}
}
