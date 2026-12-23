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

// Receive processes one peer stream and waits for pending sends before returning.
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

func (s *endpointReader) onConnectRequest(rs *readerStream, req *ConnectRequest) (bool, error) {
	conn := req.GetServerConnection()
	if conn == nil {
		return false, errors.New("missing server connection")
	}
	blocked := s.remote.BlockList().IsBlocked(conn.MemberId)
	err := rs.send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectResponse{
			ConnectResponse: &ConnectResponse{Blocked: blocked, MemberId: s.remote.actorSystem.ID},
		},
	})
	return blocked, err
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
			if msg == nil || msg.Who == nil {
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

func (s *endpointReader) suspend(toSuspend bool) {
	s.suspended.Store(toSuspend)
	if toSuspend {
		s.remote.Logger().Debug("Suspended EndpointReader")
	}
}
