package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"

	"google.golang.org/protobuf/proto"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type readerStream struct {
	stream      Remoting_ReceiveServer
	sendMu      sync.Mutex
	stopOnce    sync.Once
	disconnectC chan struct{}
	closedC     chan struct{}
}

func newReaderStream(stream Remoting_ReceiveServer) *readerStream {
	return &readerStream{
		stream:      stream,
		disconnectC: make(chan struct{}),
		closedC:     make(chan struct{}),
	}
}

func (rs *readerStream) send(msg *RemoteMessage) error {
	rs.sendMu.Lock()
	defer rs.sendMu.Unlock()
	return rs.stream.Send(msg)
}

func (rs *readerStream) notifyDisconnect() {
	rs.stopOnce.Do(func() {
		close(rs.disconnectC)
	})
}

type endpointReader struct {
	UnimplementedRemotingServer
	suspended atomic.Bool
	remote    *Remote
}

func newEndpointReader(r *Remote) *endpointReader {
	return &endpointReader{
		remote: r,
	}
}

func (s *endpointReader) Receive(stream Remoting_ReceiveServer) error {
	rs := newReaderStream(stream)
	s.remote.edpManager.endpointReaderConnections.Store(stream, rs)
	if s.remote.edpManager.stopped.Load() {
		rs.notifyDisconnect()
	}
	done := make(chan struct{})
	defer func() {
		s.remote.edpManager.endpointReaderConnections.Delete(stream)
		close(rs.closedC)
		<-done
		s.remote.Logger().Info("EndpointReader is closing")
	}()

	go func() {
		defer close(done)
		select {
		case <-rs.disconnectC:
			s.remote.Logger().Debug("EndpointReader is telling to remote that it's leaving")
			err := rs.send(&RemoteMessage{
				MessageType: &RemoteMessage_DisconnectRequest{
					DisconnectRequest: &DisconnectRequest{},
				},
			})
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to send disconnection message", slog.Any("error", err))
			}
		case <-rs.closedC:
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
		case s.suspended.Load():
			continue
		case msg == nil:
			continue
		}

		switch t := msg.MessageType.(type) {
		case *RemoteMessage_ConnectRequest:
			s.remote.Logger().Debug("EndpointReader received connect request", slog.Any("message", t.ConnectRequest))
			c := t.ConnectRequest
			_, err := s.onConnectRequest(rs, c)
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
	return s.onConnectRequest(newReaderStream(stream), c)
}

func (s *endpointReader) onConnectRequest(rs *readerStream, c *ConnectRequest) (bool, error) {
	if c == nil {
		return true, errors.New("nil connect request")
	}
	switch connType := c.ConnectionType.(type) {
	case *ConnectRequest_ServerConnection:
		{
			sc := connType.ServerConnection
			s.onServerConnection(rs, sc)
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

func (s *endpointReader) onMessageBatch(m *MessageBatch) error {
	if m == nil {
		return errors.New("nil message batch")
	}
	var (
		sender *actor.PID
		target *actor.PID
		err    error
	)

	for _, envelope := range m.Envelopes {
		if envelope == nil {
			return errors.New("nil message envelope")
		}
		data := envelope.MessageData

		sender, err = deserializeSender(envelope.Sender, envelope.SenderRequestId, m.Senders)
		if err != nil {
			s.remote.Logger().Error("EndpointReader received message with invalid sender", slog.Int("sender", int(envelope.Sender)), slog.Any("error", err))
			return err
		}
		target, err = deserializeTarget(envelope.Target, envelope.TargetRequestId, m.Targets, s.remote.actorSystem.Address())
		if err != nil || target == nil {
			s.remote.Logger().Error("EndpointReader received message with unknown target", slog.Int("target", int(envelope.Target)), slog.Int("targetRequestId", int(envelope.TargetRequestId)))
			return errors.New("unknown target")
		}

		if envelope.TypeId < 0 || int(envelope.TypeId) >= len(m.TypeNames) {
			s.remote.Logger().Error("EndpointReader received message with invalid type id", slog.Int("typeId", int(envelope.TypeId)), slog.Int("typeNamesLen", len(m.TypeNames)))
			return fmt.Errorf("type id %d out of range", envelope.TypeId)
		}
		typeName := m.TypeNames[envelope.TypeId]
		if s.remote.metricsEnabled {
			_ctx := context.Background()
			attrs := append(actor.SystemLabels(s.remote.actorSystem), attribute.String("messagetype", typeName))
			s.remote.metrics.RemoteDeserializedMessageCount.Add(_ctx, 1, metric.WithAttributes(attrs...))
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
			if msg.Who == nil {
				s.remote.Logger().Warn("EndpointReader received Terminated with nil Who", slog.String("target", target.Id))
				continue
			}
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

func deserializeSender(index int32, requestID uint32, arr []*actor.PID) (*actor.PID, error) {
	if index == 0 {
		return nil, nil
	}
	if index < 0 || int(index-1) >= len(arr) {
		return nil, fmt.Errorf("sender index %d out of range", index)
	}
	pid := arr[index-1]
	if pid == nil {
		return nil, nil
	}

	// if request id is used, clone the PID first so we don't corrupt the lookup
	if requestID > 0 {
		if cloned, ok := proto.Clone(pid).(*actor.PID); ok && cloned != nil {
			cloned.RequestId = requestID
			pid = cloned
		}
	}
	return pid, nil
}

func deserializeTarget(index int32, requestID uint32, arr []string, address string) (*actor.PID, error) {
	if index < 0 || int(index) >= len(arr) {
		return nil, fmt.Errorf("target index %d out of range", index)
	}
	pid := actor.NewPID(address, arr[index])
	pid.RequestId = requestID
	return pid, nil
}

func (s *endpointReader) onServerConnection(rs *readerStream, sc *ServerConnection) {
	if sc == nil {
		s.remote.Logger().Error("EndpointReader received nil server connection")
		return
	}
	if s.remote.BlockList().IsBlocked(sc.MemberId) {
		s.remote.Logger().Debug("EndpointReader is blocked")

		err := rs.send(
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
		err := rs.send(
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
	s.suspended.Store(toSuspend)
	if toSuspend {
		s.remote.Logger().Debug("Suspended EndpointReader")
	}
}
