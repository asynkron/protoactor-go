package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Guardians ignore user messages and Stop themselves. Their names are not
// reserved: user actors named guardian-service must keep normal semantics.
func isProtectedInfrastructurePID(id string) bool {
	switch id {
	case "activator", "EndpointSupervisor", "deadletter", "eventstream", "$eventstream", "$gossip", "gossip", "partition-activator", "$pubsub-delivery":
		return true
	}
	return strings.HasPrefix(id, "EndpointSupervisor/")
}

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
	// Admit the transport before reading caller-controlled identities or payloads.
	if err := s.remote.authenticate(stream.Context()); err != nil {
		return err
	}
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

	var peer *ServerConnection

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
			if peer != nil {
				s.remote.Logger().Warn("EndpointReader rejected duplicate ConnectRequest on active stream")
				return status.Error(codes.FailedPrecondition, "already connected")
			}
			s.remote.Logger().Debug("EndpointReader received connect request", slog.Any("message", t.ConnectRequest))
			c := t.ConnectRequest
			peer, err = s.onConnectRequest(rs, c)
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to handle connect request", slog.Any("error", err))
				return err
			}
		case *RemoteMessage_MessageBatch:
			if peer == nil {
				s.remote.Logger().Warn("EndpointReader rejected MessageBatch before ConnectRequest handshake")
				return status.Error(codes.FailedPrecondition, "connect request required before message batch")
			}
			if s.remote.BlockList().IsBlocked(peer.MemberId) {
				return status.Error(codes.PermissionDenied, "member is blocked")
			}
			m := t.MessageBatch
			err := s.handleMessageBatch(m, peer)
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

func (s *endpointReader) onConnectRequest(rs *readerStream, req *ConnectRequest) (*ServerConnection, error) {
	conn := req.GetServerConnection()
	if conn == nil || conn.MemberId == "" {
		return nil, status.Error(codes.InvalidArgument, "server connection with member ID required")
	}
	blocked := s.remote.BlockList().IsBlocked(conn.MemberId)
	err := rs.send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectResponse{
			ConnectResponse: &ConnectResponse{Blocked: blocked, MemberId: s.remote.actorSystem.ID},
		},
	})
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, status.Error(codes.PermissionDenied, "member is blocked")
	}
	return conn, nil
}

func (s *endpointReader) onMessageBatch(batch *MessageBatch) error {
	return s.handleMessageBatch(batch, nil)
}

func (s *endpointReader) handleMessageBatch(batch *MessageBatch, peer *ServerConnection) error {
	if batch == nil {
		return errors.New("nil message batch")
	}

	if cfg := s.remote.config; cfg != nil && cfg.MaxBatchEnvelopes > 0 && len(batch.Envelopes) > cfg.MaxBatchEnvelopes {
		return status.Error(codes.ResourceExhausted, "message batch exceeds envelope limit")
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

		sender := deserializeSender(envelope.Sender, envelope.SenderRequestId, batch.Senders, peer.GetAddress())
		target := deserializeTarget(envelope.Target, envelope.TargetRequestId, batch.Targets, s.remote.actorSystem.Address())

		typeName := batch.TypeNames[envelope.TypeId]
		if s.remote.metricsEnabled {
			ctx := context.Background()
			attrs := append(actor.SystemLabels(s.remote.actorSystem), attribute.String("messagetype", typeName))
			s.remote.metrics.RemoteDeserializedMessageCount.Add(ctx, 1, metric.WithAttributes(attrs...))
		}

		message, err := Deserialize(data, typeName, envelope.SerializerId)
		if err != nil {
			// A codec failure belongs to this envelope, not the peer stream or
			// the other deliveries sharing its batch.
			s.remote.Logger().Error("EndpointReader failed to deserialize message",
				slog.Any("error", err), slog.String("type", typeName),
				slog.Int("serializer", int(envelope.SerializerId)), slog.String("target", target.Id))
			continue
		}

		// translate from on-the-wire representation to in-process representation
		// this only applies to root level messages, and never on nested child messages
		if v, ok := message.(RootSerialized); ok {
			message, err = v.Deserialize()
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to convert root message",
					slog.Any("error", err), slog.String("type", typeName),
					slog.Int("serializer", int(envelope.SerializerId)), slog.String("target", target.Id))
				continue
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
			s.remote.edpManager.remoteTerminate(rt, peer)
		case *actor.Watch, *actor.Unwatch, *actor.Stop:
			if _, stopping := msg.(*actor.Stop); stopping && isProtectedInfrastructurePID(target.Id) {
				continue
			}
			if watch, ok := msg.(*actor.Watch); ok && watch.GetWatcher() == nil {
				continue
			}
			if unwatch, ok := msg.(*actor.Unwatch); ok && unwatch.GetWatcher() == nil {
				continue
			}
			if ref, ok := s.remote.actorSystem.ProcessRegistry.GetLocal(target.Id); ok {
				ref.SendSystemMessage(target, msg)
			}
		case actor.SystemMessage, actor.MailboxMessage:
			// Other system messages (Restart, Failure, SuspendMailbox, ResumeMailbox) are local-only.
			s.remote.Logger().Warn("EndpointReader rejected unsupported remote SystemMessage",
				slog.String("pid", target.Id), slog.String("type", fmt.Sprintf("%T", msg)))
			continue
		default:
			if _, isPoison := message.(*actor.PoisonPill); isPoison && isProtectedInfrastructurePID(target.Id) {
				s.remote.Logger().Warn("EndpointReader blocked remote PoisonPill targeting protected infrastructure actor", slog.String("pid", target.Id))
				continue
			}
			if (target.Id == "eventstream" || target.Id == "$eventstream") && typeName == "cluster.ClusterTopology" {
				s.remote.Logger().Warn("EndpointReader blocked remote ClusterTopology targeting local eventstream")
				continue
			}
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

func deserializeSender(index int32, requestID uint32, senders []*actor.PID, peerAddress string) *actor.PID {
	if index == 0 {
		return nil
	}
	pid := senders[index-1]

	// Proto.Remote omits the address of a sender on the connected peer.
	// An explicit address belongs to a forwarded sender. Neither the address
	// nor an envelope's request ID may mutate the shared sender table.
	address := pid.Address
	if address == "" {
		address = peerAddress
	}
	if requestID == 0 {
		if address == pid.Address {
			return pid
		}
		requestID = pid.RequestId
	}
	return &actor.PID{Address: address, Id: pid.Id, RequestId: requestID}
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
