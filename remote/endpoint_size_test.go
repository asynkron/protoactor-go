package remote

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type sizeTestClientStream struct {
	grpc.ClientStream
	finished chan<- error
}

// RecvMsg observes the writer's real receive loop without a competing reader.
func (s *sizeTestClientStream) RecvMsg(message interface{}) error {
	err := s.ClientStream.RecvMsg(message)
	if err != nil {
		s.finished <- err
	}
	return err
}

func sizeTestMessage(name string) *RemoteMessage {
	return &RemoteMessage{MessageType: &RemoteMessage_MessageBatch{MessageBatch: &MessageBatch{
		Targets: []string{"target"}, TypeNames: []string{"remote.ActorPidRequest"},
		Envelopes: []*MessageEnvelope{{SerializerId: 1,
			MessageData:   []byte(`{"name":"` + name + `"}`),
			MessageHeader: &MessageHeader{HeaderData: map[string]string{"trace": "size-test"}},
		}},
	}}}
}

func TestEndpointConfiguredGRPCMessageLimits(t *testing.T) {
	for _, direction := range []string{"server receive", "client send", "server send", "client receive"} {
		t.Run(direction, func(t *testing.T) {
			for _, oversized := range []bool{false, true} {
				name := "below"
				if oversized {
					name = "above"
				}
				t.Run(name, func(t *testing.T) {
					// Deadlines bound only a hung harness. Stream completion establishes
					// delivery/rejection before inspecting the receiving process.
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					t.Cleanup(cancel)
					payload := strings.Repeat("x", 900)
					message := sizeTestMessage(payload)
					response := &RemoteMessage{MessageType: &RemoteMessage_ConnectResponse{
						ConnectResponse: &ConnectResponse{MemberId: payload},
					}}
					outbound := direction == "server send" || direction == "client receive"
					boundary := proto.Size(message) + 1
					if outbound {
						boundary = proto.Size(response) + 1
					}
					if oversized {
						payload += "xx"
						message = sizeTestMessage(payload)
						response.GetConnectResponse().MemberId = payload
					}
					encodedSize := proto.Size(message)
					if outbound {
						encodedSize = proto.Size(response)
					}
					if oversized {
						require.Equal(t, boundary+1, encodedSize)
					} else {
						require.Equal(t, boundary-1, encodedSize)
					}

					serverConfig := Configure("127.0.0.1", 0)
					clientConfig := Configure("127.0.0.1", 0)
					serverFinished := make(chan struct{})
					WithServerOptions(grpc.ChainStreamInterceptor(func(service interface{}, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
						defer close(serverFinished)
						return handler(service, stream)
					}))(serverConfig)
					clientFinished := make(chan error, 1)
					WithDialOptions(grpc.WithStreamInterceptor(func(ctx context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, method string, streamer grpc.Streamer, options ...grpc.CallOption) (grpc.ClientStream, error) {
						stream, err := streamer(ctx, desc, conn, method, options...)
						if err != nil {
							return nil, err
						}
						return &sizeTestClientStream{ClientStream: stream, finished: clientFinished}, nil
					}))(clientConfig)
					// Install permissive options first to exercise append precedence
					// as well as actual enforcement by the production endpoints.
					switch direction {
					case "server receive":
						WithServerOptions(grpc.MaxRecvMsgSize(boundary * 2))(serverConfig)
						WithServerOptions(grpc.MaxRecvMsgSize(boundary))(serverConfig)
					case "client send":
						WithCallOptions(grpc.MaxCallSendMsgSize(boundary * 2))(clientConfig)
						WithCallOptions(grpc.MaxCallSendMsgSize(boundary))(clientConfig)
					case "server send":
						WithServerOptions(grpc.MaxSendMsgSize(boundary * 2))(serverConfig)
						WithServerOptions(grpc.MaxSendMsgSize(boundary))(serverConfig)
					case "client receive":
						WithCallOptions(grpc.MaxCallRecvMsgSize(boundary * 2))(clientConfig)
						WithCallOptions(grpc.MaxCallRecvMsgSize(boundary))(clientConfig)
					}
					serverSystem := actor.NewActorSystem()
					t.Cleanup(serverSystem.Shutdown)
					if outbound {
						// The reader sends its member ID in the real handshake response.
						serverSystem.ID = payload
					}
					receiver := &batchReceiver{}
					_, added := serverSystem.ProcessRegistry.Add(receiver, "target")
					require.True(t, added)
					server := NewRemote(serverSystem, serverConfig)
					server.Start()
					t.Cleanup(func() { server.Shutdown(false) })
					clientSystem := actor.NewActorSystem()
					t.Cleanup(clientSystem.Shutdown)
					clientRemote := NewRemote(clientSystem, clientConfig)
					// Give initializeInternal a harness deadline without starting another
					// actor endpoint manager or replacing the production gRPC client.
					clientRemote.edpManager = &endpointManager{ctx: ctx}
					writer := &endpointWriter{remote: clientRemote, config: clientConfig, address: serverSystem.Address()}
					err := writer.initializeInternal()
					if outbound && oversized {
						require.Equal(t, codes.ResourceExhausted, status.Code(err))
						return
					}
					require.NoError(t, err)
					t.Cleanup(func() {
						writer.streamCancel()
						_ = writer.conn.Close()
					})
					if outbound {
						require.NoError(t, writer.stream.CloseSend())
						select {
						case err = <-clientFinished:
							require.ErrorIs(t, err, io.EOF)
						case <-ctx.Done():
							t.Fatal("writer receive loop did not finish")
						}
						return
					}
					err = writer.stream.Send(message)
					if oversized && direction == "client send" {
						require.Equal(t, codes.ResourceExhausted, status.Code(err))
					} else {
						require.NoError(t, err)
					}
					// CloseSend lets the reader finish even when the client refuses to
					// send. Join both endpoints before inspecting process deliveries.
					_ = writer.stream.CloseSend()
					select {
					case err = <-clientFinished:
					case <-ctx.Done():
						t.Fatal("writer receive loop did not finish")
					}
					if oversized && direction == "server receive" {
						require.Equal(t, codes.ResourceExhausted, status.Code(err))
					} else if !oversized {
						require.ErrorIs(t, err, io.EOF)
					}
					select {
					case <-serverFinished:
					case <-ctx.Done():
						t.Fatal("reader did not finish")
					}
					if oversized {
						require.Empty(t, receiver.deliveries)
						return
					}
					require.Len(t, receiver.deliveries, 1)
					header, delivered, _ := actor.UnwrapEnvelope(receiver.deliveries[0].message)
					require.IsType(t, &ActorPidRequest{}, delivered)
					require.Equal(t, payload, delivered.(*ActorPidRequest).Name)
					require.Equal(t, "size-test", header.Get("trace"))
				})
			}
		})
	}
}
