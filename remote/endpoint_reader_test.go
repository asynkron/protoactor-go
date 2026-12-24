package remote

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type controlledReaderStream struct {
	grpc.ServerStream
	ctx      context.Context
	reading  chan struct{}
	received chan error
	sent     chan *RemoteMessage
}

// Context supplies the harness cancellation boundary.
func (s *controlledReaderStream) Context() context.Context { return s.ctx }

// Recv waits for a controlled transport completion.
func (s *controlledReaderStream) Recv() (*RemoteMessage, error) {
	close(s.reading)
	select {
	case err := <-s.received:
		return nil, err
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

// Send exposes the reader's peer notification to the scenario.
func (s *controlledReaderStream) Send(message *RemoteMessage) error {
	select {
	case s.sent <- message:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func TestEndpointReaderConnectionCleanup(t *testing.T) {
	transportError := errors.New("transport failed")
	for _, scenario := range []struct {
		name     string
		err      error
		shutdown bool
	}{
		{name: "EOF", err: io.EOF},
		{name: "transport error", err: transportError},
		{name: "manager shutdown", err: io.EOF, shutdown: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			remote := NewRemote(actor.NewActorSystem(), Configure("localhost", 0))
			t.Cleanup(remote.actorSystem.Shutdown)
			remote.edpManager = newEndpointManager(remote)
			// Bound reader execution, without charging actor-system setup against
			// the transport harness deadline.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			stream := &controlledReaderStream{
				ctx: ctx, reading: make(chan struct{}), received: make(chan error, 1), sent: make(chan *RemoteMessage, 1),
			}
			returned := make(chan error, 1)
			go func() { returned <- newEndpointReader(remote).Receive(stream) }()
			select {
			case <-stream.reading:
			case <-ctx.Done():
				t.Fatal("reader did not start")
			}
			// Capture the producer's handle before Receive unregisters, just as a
			// concurrent endpointManager.stop Range callback can do.
			value, registered := remote.edpManager.endpointReaderConnections.Load(stream)
			require.True(t, registered)
			registration := value.(*readerStream)
			if scenario.shutdown {
				registration.notifyDisconnect()
				select {
				case message := <-stream.sent:
					require.NotNil(t, message.GetDisconnectRequest())
				case <-ctx.Done():
					t.Fatal("manager shutdown did not notify the peer")
				}
			}
			stream.received <- scenario.err
			select {
			case err := <-returned:
				if scenario.err == io.EOF {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, scenario.err)
				}
			case <-ctx.Done():
				t.Fatal("reader did not release its connection")
			}
			_, retained := remote.edpManager.endpointReaderConnections.Load(stream)
			require.False(t, retained, "completed streams must not remain registered")
			// A manager that loaded the registration before cleanup can still
			// signal it after EOF or a transport error, including a second time.
			registration.notifyDisconnect()
			registration.notifyDisconnect()
			require.Empty(t, stream.sent, "no sends after Receive returns")
		})
	}
}
