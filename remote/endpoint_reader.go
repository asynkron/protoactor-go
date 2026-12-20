package remote

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"golang.org/x/net/context"
)

func isProtectedInfrastructurePID(id string) bool {
	switch id {
	case "activator", "EndpointSupervisor", "deadletter", "eventstream", "gossip", "partition-activator", "$pubsub-delivery":
		return true
	default:
		return strings.HasPrefix(id, "guardian") || strings.HasPrefix(id, "EndpointSupervisor/")
	}
}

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

func (s *endpointReader) Receive(stream Remoting_ReceiveServer) error {
	disconnectChan := make(chan bool, 1)
	s.remote.edpManager.endpointReaderConnections.Store(stream, disconnectChan)
	defer func() {
		s.remote.Logger().Info("EndpointReader is closing")
		close(disconnectChan)
	}()

	go func() {
		// endpointManager sends true
		// endpointReader sends false
		if <-disconnectChan {
			s.remote.Logger().Debug("EndpointReader is telling to remote that it's leaving")
			err := stream.Send(&RemoteMessage{
				MessageType: &RemoteMessage_DisconnectRequest{
					DisconnectRequest: &DisconnectRequest{},
				},
			})
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to send disconnection message", slog.Any("error", err))
			}
		} else {
			s.remote.edpManager.endpointReaderConnections.Delete(stream)
			s.remote.Logger().Debug("EndpointReader removed active endpoint from endpointManager")
		}
	}()

	connected := false
	var peerMemberID string

	for {
		msg, err := stream.Recv()
		switch {
		case errors.Is(err, io.EOF):
			s.remote.Logger().Info("EndpointReader stream closed")
			disconnectChan <- false
			return nil
		case err != nil:
			s.remote.Logger().Info("EndpointReader failed to read", slog.Any("error", err))
			return err
		case s.suspended:
			continue
		}

		switch t := msg.MessageType.(type) {
		case *RemoteMessage_ConnectRequest:
			if connected {
				s.remote.Logger().Warn("EndpointReader rejected duplicate ConnectRequest on active stream")
				return status.Error(codes.FailedPrecondition, "already connected")
			}
			s.remote.Logger().Debug("EndpointReader received connect request", slog.Any("message", t.ConnectRequest))
			c := t.ConnectRequest
			memberID, err := s.handleConnectRequest(stream, c)
			if err != nil {
				s.remote.Logger().Error("EndpointReader failed to handle connect request", slog.Any("error", err))
				return err
			}
			connected = true
			peerMemberID = memberID
		case *RemoteMessage_MessageBatch:
			if !connected {
				s.remote.Logger().Warn("EndpointReader rejected MessageBatch before ConnectRequest handshake")
				return status.Error(codes.FailedPrecondition, "connect request required before message batch")
			}
			if peerMemberID != "" && s.remote.BlockList().IsBlocked(peerMemberID) {
				s.remote.Logger().Warn("EndpointReader closing stream for blocked member", slog.String("memberId", peerMemberID))
				return status.Errorf(codes.PermissionDenied, "member %s is blocked", peerMemberID)
			}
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
	_, err := s.handleConnectRequest(stream, c)
	return err != nil, err
}

func (s *endpointReader) handleConnectRequest(stream Remoting_ReceiveServer, c *ConnectRequest) (string, error) {
	if c == nil {
		return "", status.Error(codes.InvalidArgument, "nil connect request")
	}
	switch connType := c.ConnectionType.(type) {
	case *ConnectRequest_ServerConnection:
		sc := connType.ServerConnection
		if err := s.onServerConnection(stream, sc); err != nil {
			return "", err
		}
		return sc.MemberId, nil
	case *ConnectRequest_ClientConnection:
		// TODO implement me
		s.remote.Logger().Error("ClientConnection not implemented")
		return "", status.Error(codes.Unimplemented, "client connection not implemented")
	default:
		s.remote.Logger().Error("EndpointReader received unknown connection type")
		return "", status.Error(codes.InvalidArgument, "unknown connection type")
	}
}

func (s *endpointReader) onMessageBatch(m *MessageBatch) error {
	if m == nil {
		return errors.New("nil message batch")
	}
	if maxEnvelopes := s.remote.config.MaxBatchEnvelopes; maxEnvelopes > 0 && len(m.Envelopes) > maxEnvelopes {
		return status.Errorf(codes.ResourceExhausted, "message batch exceeds max envelopes limit (%d > %d)", len(m.Envelopes), maxEnvelopes)
	}
	var (
		sender *actor.PID
		target *actor.PID
	)

	for _, envelope := range m.Envelopes {
		data := envelope.MessageData

		sender = deserializeSender(envelope.Sender, envelope.SenderRequestId, m.Senders)
		target = deserializeTarget(envelope.Target, envelope.TargetRequestId, m.Targets, s.remote.actorSystem.Address())
		if target == nil {
			s.remote.Logger().Error("EndpointReader received message with unknown target", slog.Int("target", int(envelope.Target)), slog.Int("targetRequestId", int(envelope.TargetRequestId)))
			return errors.New("unknown target")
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
			rt := &remoteTerminate{
				Watchee: msg.Who,
				Watcher: target,
			}
			s.remote.edpManager.remoteTerminate(rt)
		case *actor.Watch, *actor.Unwatch:
			// attempt to get a local process reference
			ref, ok := s.remote.actorSystem.ProcessRegistry.GetLocal(target.Id)
			if !ok {
				// drop the message if the target process does not exist
				s.remote.Logger().Warn("EndpointReader failed to get local process", slog.String("pid", target.Id))
				continue
			}
			ref.SendSystemMessage(target, msg)
		case *actor.Stop:
			if isProtectedInfrastructurePID(target.Id) {
				s.remote.Logger().Warn("EndpointReader blocked remote Stop targeting protected infrastructure actor", slog.String("pid", target.Id))
				continue
			}
			ref, ok := s.remote.actorSystem.ProcessRegistry.GetLocal(target.Id)
			if !ok {
				s.remote.Logger().Warn("EndpointReader failed to get local process", slog.String("pid", target.Id))
				continue
			}
			ref.SendSystemMessage(target, msg)
		case actor.SystemMessage:
			// Other system messages (Restart, Failure, SuspendMailbox, ResumeMailbox) are local-only.
			s.remote.Logger().Warn("EndpointReader rejected unsupported remote SystemMessage",
				slog.String("pid", target.Id), slog.String("type", fmt.Sprintf("%T", msg)))
			continue
		default:
			if _, isPoison := message.(*actor.PoisonPill); isPoison && isProtectedInfrastructurePID(target.Id) {
				s.remote.Logger().Warn("EndpointReader blocked remote PoisonPill targeting protected infrastructure actor", slog.String("pid", target.Id))
				continue
			}
			if target.Id == "eventstream" && typeName == "cluster.ClusterTopology" {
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

func deserializeSender(index int32, requestID uint32, arr []*actor.PID) *actor.PID {
	if index == 0 {
		return nil
	}
	pid := arr[index-1]

	// if request id is used, clone the PID first so we don't corrupt the lookup
	if requestID > 0 {
		pid, _ = proto.Clone(pid).(*actor.PID)
		pid.RequestId = requestID
	}
	return pid
}

func deserializeTarget(index int32, requestID uint32, arr []string, address string) *actor.PID {
	pid := actor.NewPID(address, arr[index])
	pid.RequestId = requestID
	return pid
}

func (s *endpointReader) onServerConnection(stream Remoting_ReceiveServer, sc *ServerConnection) error {
	if sc == nil {
		return status.Error(codes.InvalidArgument, "nil server connection")
	}
	if sc.MemberId == "" {
		return status.Error(codes.InvalidArgument, "empty member id")
	}
	if s.remote.BlockList().IsBlocked(sc.MemberId) {
		s.remote.Logger().Warn("EndpointReader rejected connection from blocked member", slog.String("memberId", sc.MemberId), slog.String("address", sc.Address))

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
		return status.Errorf(codes.PermissionDenied, "member %s is blocked", sc.MemberId)
	}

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
		return err
	}
	return nil
}

func (s *endpointReader) suspend(toSuspend bool) {
	s.suspended = toSuspend
	if toSuspend {
		s.remote.Logger().Debug("Suspended EndpointReader")
	}
}
