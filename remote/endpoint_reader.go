package remote

import (
	"errors"
	"fmt"
	"io"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"golang.org/x/net/context"
)

type endpointReader struct {
	suspended bool
	remote    *Remote
}

func (s *endpointReader) mustEmbedUnimplementedRemotingServer() {
	// TODO implement me
	panic("implement me")
}

func (s *endpointReader) ListProcesses(_ context.Context, _ *ListProcessesRequest) (*ListProcessesResponse, error) {
	panic("implement me")
}

func (s *endpointReader) GetProcessDiagnostics(_ context.Context, _ *GetProcessDiagnosticsRequest) (*GetProcessDiagnosticsResponse, error) {
	panic("implement me")
}

func newEndpointReader(r *Remote) *endpointReader {
	return &endpointReader{
		remote: r,
	}
}

// Receive decodes incoming batches and releases the reader registration on exit.
func (s *endpointReader) Receive(stream Remoting_ReceiveServer) error {
	disconnectChan := make(chan bool, 1)
	readerDone := make(chan struct{})
	s.remote.edpManager.endpointReaderConnections.Store(stream, disconnectChan)
	defer func() {
		s.remote.edpManager.endpointReaderConnections.Delete(stream)
		close(readerDone)
		s.remote.Logger().Info("EndpointReader is closing")
	}()

	go func() {
		// The manager may have loaded this channel before unregistration. Never
		// close a channel it can still send to; readerDone owns local completion.
		select {
		case <-readerDone:
			return
		case <-disconnectChan:
			s.remote.Logger().Debug("EndpointReader is telling to remote that it's leaving")
			err := stream.Send(&RemoteMessage{
				MessageType: &RemoteMessage_DisconnectRequest{
					DisconnectRequest: &DisconnectRequest{},
				},
			})
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to send disconnection message", slog.Any("error", err))
			}
		}
	}()

	for {
		msg, err := stream.Recv()
		switch {
		case errors.Is(err, io.EOF):
			s.remote.Logger().Info("EndpointReader stream closed")
			return nil
		case err != nil:
			s.remote.Logger().Info("EndpointReader failed to read", slog.Any("error", err))
			return err
		case s.suspended:
			continue
		}

		switch t := msg.MessageType.(type) {
		case *RemoteMessage_ConnectRequest:
			s.remote.Logger().Debug("EndpointReader received connect request", slog.Any("message", t.ConnectRequest))
			c := t.ConnectRequest
			_, err := s.OnConnectRequest(stream, c)
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to handle connect request", slog.Any("error", err))
				return err
			}
		case *RemoteMessage_MessageBatch:
			m := t.MessageBatch
			err := s.onMessageBatch(m)
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to handle message batch", slog.Any("error", err))
				return err
			}
		default:
			{
				s.remote.Logger().Warn("EndpointReader received unknown message type")
			}
		}
	}
}

func (s *endpointReader) OnConnectRequest(stream Remoting_ReceiveServer, c *ConnectRequest) (bool, error) {
	switch connType := c.ConnectionType.(type) {
	case *ConnectRequest_ServerConnection:
		{
			sc := connType.ServerConnection
			s.onServerConnection(stream, sc)
		}
	case *ConnectRequest_ClientConnection:
		{
			// TODO implement me
			s.remote.Logger().Error("ClientConnection not implemented")
		}
	default:
		s.remote.Logger().Error("EndpointReader received unknown connection type")
		return true, nil
	}
	return false, nil
}

func (s *endpointReader) onMessageBatch(batch *MessageBatch) error {
	if batch == nil {
		return errors.New("nil message batch")
	}

	for i, envelope := range batch.Envelopes {
		if envelope == nil {
			return fmt.Errorf("nil envelope at index %d", i)
		}
		// Validate peer-supplied references before indexing, cloning or decoding.
		// Sender zero is the no-sender sentinel; other sender indexes are one-based.
		if envelope.Sender < 0 || int64(envelope.Sender) > int64(len(batch.Senders)) {
			return fmt.Errorf("envelope %d: invalid sender index %d", i, envelope.Sender)
		}
		if envelope.Sender > 0 && batch.Senders[envelope.Sender-1] == nil {
			return fmt.Errorf("envelope %d: nil sender at index %d", i, envelope.Sender)
		}
		if envelope.Target < 0 || int64(envelope.Target) >= int64(len(batch.Targets)) {
			return fmt.Errorf("envelope %d: invalid target index %d", i, envelope.Target)
		}
		if envelope.TypeId < 0 || int64(envelope.TypeId) >= int64(len(batch.TypeNames)) {
			return fmt.Errorf("envelope %d: invalid type index %d", i, envelope.TypeId)
		}
		data := envelope.MessageData

		sender := deserializeSender(envelope.Sender, envelope.SenderRequestId, batch.Senders)
		target := deserializeTarget(envelope.Target, envelope.TargetRequestId, batch.Targets, s.remote.actorSystem.Address())

		typeName := batch.TypeNames[envelope.TypeId]
		if s.remote.metricsEnabled {
			ctx := context.Background()
			attrs := append(actor.SystemLabels(s.remote.actorSystem), attribute.String("messagetype", typeName))
			s.remote.metrics.RemoteDeserializedMessageCount.Add(ctx, 1, metric.WithAttributes(attrs...))
		}

		message, err := Deserialize(data, typeName, envelope.SerializerId)
		if err != nil {
			s.remote.Logger().Error("EndpointReader failed to deserialize", slog.Any("error", err))
			return err
		}

		// translate from on-the-wire representation to in-process representation
		// this only applies to root level messages, and never on nested child messages
		if v, ok := message.(RootSerialized); ok {
			message, err = v.Deserialize()
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to deserialize", slog.Any("error", err))
				return err
			}
		}

		switch msg := message.(type) {
		case *actor.Terminated:
			rt := &remoteTerminate{
				Watchee: msg.Who,
				Watcher: target,
			}
			s.remote.edpManager.remoteTerminate(rt)
		case actor.SystemMessage:
			// attempt to get a local process reference
			ref, ok := s.remote.actorSystem.ProcessRegistry.GetLocal(target.Id)
			if !ok {
				// drop the message if the target process does not exist
				s.remote.Logger().Warn("EndpointReader failed to get local process", slog.String("pid", target.Id))
				continue
			}
			ref.SendSystemMessage(target, msg)
		default:
			var header map[string]string

			// fast path
			if sender == nil && envelope.MessageHeader == nil {
				s.remote.actorSystem.Root.Send(target, message)
				continue
			}

			// slow path
			if envelope.MessageHeader != nil {
				header = envelope.MessageHeader.HeaderData
			}
			localEnvelope := &actor.MessageEnvelope{
				Header:  header,
				Message: message,
				Sender:  sender,
			}
			s.remote.actorSystem.Root.Send(target, localEnvelope)
		}
	}
	return nil
}

func deserializeSender(index int32, requestID uint32, senders []*actor.PID) *actor.PID {
	if index == 0 {
		return nil
	}
	pid := senders[index-1]

	// if request id is used, clone the PID first so we don't corrupt the lookup
	if requestID > 0 {
		pid, _ = proto.Clone(pid).(*actor.PID)
		pid.RequestId = requestID
	}
	return pid
}

func deserializeTarget(index int32, requestID uint32, targets []string, address string) *actor.PID {
	pid := actor.NewPID(address, targets[index])
	pid.RequestId = requestID
	return pid
}

func (s *endpointReader) onServerConnection(stream Remoting_ReceiveServer, sc *ServerConnection) {
	if s.remote.BlockList().IsBlocked(sc.MemberId) {
		s.remote.Logger().Debug("EndpointReader is blocked")

		err := stream.Send(
			&RemoteMessage{
				MessageType: &RemoteMessage_ConnectResponse{
					ConnectResponse: &ConnectResponse{
						Blocked:  true,
						MemberId: s.remote.actorSystem.ID,
					},
				},
			})
		if err != nil {
			s.remote.Logger().Error("EndpointReader failed to send ConnectResponse message", slog.Any("error", err))
		}

		address := sc.Address
		systemID := sc.MemberId
		_ = sc.BlockList

		// TODO
		_ = address
		_ = systemID
	} else {
		err := stream.Send(
			&RemoteMessage{
				MessageType: &RemoteMessage_ConnectResponse{
					ConnectResponse: &ConnectResponse{
						Blocked:  false,
						MemberId: s.remote.actorSystem.ID,
					},
				},
			})
		if err != nil {
			s.remote.Logger().Error("EndpointReader failed to send ConnectResponse message", slog.Any("error", err))
		}
	}
}

func (s *endpointReader) suspend(toSuspend bool) {
	s.suspended = toSuspend
	if toSuspend {
		s.remote.Logger().Debug("Suspended EndpointReader")
	}
}
