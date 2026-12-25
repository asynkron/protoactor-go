package remote

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestAuthenticationConfigurationFailsClosed(t *testing.T) {
	for _, secret := range []string{"", "short", strings.Repeat("a", 31), strings.Repeat("a", 4097), strings.Repeat("a", 32) + "\n", strings.Repeat("a", 32) + " ", strings.Repeat("a", 32) + "å"} {
		require.Panics(t, func() { Configure("localhost", 0, WithAuthentication(secret)) })
	}
	var missing *Config
	require.Error(t, missing.ValidateAuthentication())
	require.Error(t, Configure("localhost", 0).ValidateAuthentication())
	require.NoError(t, Configure("localhost", 0, WithAuthentication(strings.Repeat("a", 32))).ValidateAuthentication())
}

type authenticationReaderStream struct {
	grpc.ServerStream
	ctx      context.Context
	messages []*RemoteMessage
}

// Context supplies the incoming gRPC metadata for this stream.
func (s *authenticationReaderStream) Context() context.Context { return s.ctx }

// Recv supplies a finite ordered sequence of handshake and batch messages.
func (s *authenticationReaderStream) Recv() (*RemoteMessage, error) {
	if len(s.messages) == 0 {
		return nil, io.EOF
	}
	message := s.messages[0]
	s.messages = s.messages[1:]
	return message, nil
}

// Send accepts the production reader's handshake response.
func (*authenticationReaderStream) Send(*RemoteMessage) error { return nil }

// receiveAuthenticatedBatches drives the production admission, handshake and
// decode/dispatch boundary synchronously, keeping metadata assertions race free.
func receiveAuthenticatedBatches(t *testing.T, system *actor.ActorSystem, batches ...*MessageBatch) {
	t.Helper()
	const secret = "test-only-remote-secret-0000000000000"
	transport := NewRemote(system, Configure("localhost", 0, WithAuthentication(secret)))
	transport.edpManager = newEndpointManager(transport)
	defer transport.edpManager.cancel()
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs(authenticationMetadataKey, secret))
	stream := &authenticationReaderStream{ctx: ctx, messages: []*RemoteMessage{{
		MessageType: &RemoteMessage_ConnectRequest{ConnectRequest: &ConnectRequest{
			ConnectionType: &ConnectRequest_ServerConnection{ServerConnection: &ServerConnection{MemberId: "peer-member", Address: "transport-peer:1"}},
		}},
	}}}
	for _, batch := range batches {
		stream.messages = append(stream.messages, &RemoteMessage{MessageType: &RemoteMessage_MessageBatch{MessageBatch: batch}})
	}
	require.NoError(t, newEndpointReader(transport).Receive(stream))
}

func TestAuthenticationCannotBeDisabledByChangingConfiguration(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	config := Configure("localhost", 0, WithAuthentication(strings.Repeat("a", 32)))
	transport := NewRemote(system, config)
	// Options and exported configuration may be reused by an application, but
	// an existing endpoint must retain its admitted authentication policy.
	config.authenticationSecret = ""
	stream := &controlledReaderStream{ctx: t.Context()}
	require.ErrorContains(t, newEndpointReader(transport).Receive(stream), "remoting authentication required")
}
