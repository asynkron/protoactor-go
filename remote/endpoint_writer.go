package remote

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func endpointWriterProducer(remote *Remote, lazy *endpointLazy, config *Config) actor.Producer {
	return func() actor.Actor {
		return &endpointWriter{
			address: lazy.address,
			lazy:    lazy,
			config:  config,
			remote:  remote,
		}
	}
}

type endpointWriter struct {
	config       *Config
	address      string
	lazy         *endpointLazy
	conn         *grpc.ClientConn
	stream       Remoting_ReceiveClient
	streamCancel context.CancelFunc
	remote       *Remote
}

func (state *endpointWriter) connectionContext() context.Context {
	if manager := state.remote.edpManager; manager != nil {
		return manager.ctx
	}
	return context.Background()
}

func (state *endpointWriter) initialize(_ actor.Context) {
	ctx := state.connectionContext()
	attempts := max(1, state.config.MaxRetryCount)
	for attempt := range attempts {
		if ctx.Err() != nil || state.remote.actorSystem.IsStopped() {
			break
		}
		err := state.initializeInternal()
		if err == nil {
			return
		}
		state.remote.Logger().Error("EndpointWriter failed to connect", slog.String("address", state.address), slog.Any("error", err), slog.Int("attempt", attempt+1))
		if errors.Is(err, ErrBlocked) || attempt+1 == attempts || state.remote.actorSystem.IsStopped() {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	state.publishTermination()
}

func (state *endpointWriter) publishTermination() {
	state.remote.actorSystem.EventStream.Publish(&EndpointTerminatedEvent{Address: state.address, endpoint: state.lazy})
}

func (state *endpointWriter) initializeInternal() error {
	conn, err := grpc.NewClient(state.address, state.config.DialOptions...)
	if err != nil {
		return err
	}
	// This attempt owns the connection until the handshake succeeds. Closing it
	// also cancels any stream created below, including a failed handshake.
	ctx, cancel := context.WithCancel(state.connectionContext())
	timeout := state.config.HandshakeTimeout
	if timeout <= 0 {
		timeout = defaultHandshakeTimeout
	}
	// A stream deadline would also expire a healthy long-lived connection.
	// Cancel only while the handshake is in flight.
	timer := time.AfterFunc(timeout, cancel)
	established := false
	defer func() {
		if !established {
			timer.Stop()
			cancel()
			_ = conn.Close()
		}
	}()
	client := NewRemotingClient(conn)
	if secret := state.remote.authenticationSecret; secret != "" {
		// Copy metadata so other per-call headers and credentials keep their semantics.
		outgoing, _ := metadata.FromOutgoingContext(ctx)
		outgoing = outgoing.Copy()
		outgoing.Set(authenticationMetadataKey, secret)
		ctx = metadata.NewOutgoingContext(ctx, outgoing)
	}
	stream, err := client.Receive(ctx, state.config.CallOptions...)
	if err != nil {
		state.remote.Logger().Error("EndpointWriter failed to create receive stream", slog.String("address", state.address), slog.Any("error", err))
		return err
	}

	err = stream.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{
						MemberId:  state.remote.actorSystem.ID,
						Address:   state.remote.actorSystem.Address(),
						BlockList: state.remote.BlockList().BlockedMembers().ToSlice(),
					},
				},
			},
		},
	})
	if err != nil {
		state.remote.Logger().Error("EndpointWriter failed to send connect request", slog.String("address", state.address), slog.Any("error", err))
		return err
	}

	connection, err := stream.Recv()
	if !timer.Stop() {
		return status.Error(codes.DeadlineExceeded, "remote handshake timed out")
	}
	if err != nil {
		return err
	}
	response := connection.GetConnectResponse()
	if response == nil {
		return errors.New("invalid connect response")
	}
	if response.Blocked || state.remote.BlockList().IsBlocked(response.MemberId) {
		return ErrBlocked
	}

	state.conn = conn
	state.stream = stream
	state.streamCancel = cancel
	established = true
	if state.lazy != nil {
		state.lazy.setPeerID(response.MemberId)
	}

	go func() {
		_, err := stream.Recv()
		switch {
		case ctx.Err() != nil:
			// Local shutdown or a replaced stream must not tear down its successor.
			return
		case errors.Is(err, io.EOF):
			state.remote.Logger().Debug("EndpointWriter stream completed", slog.String("address", state.address))
		case err != nil:
			state.remote.Logger().Error("EndpointWriter lost connection", slog.String("address", state.address), slog.Any("error", err))
		default: // DisconnectRequest
			state.remote.Logger().Info("EndpointWriter got DisconnectRequest from remote", slog.String("address", state.address))
		}
		state.publishTermination()
	}()

	connected := &EndpointConnectedEvent{Address: state.address, endpoint: state.lazy}
	state.remote.actorSystem.EventStream.Publish(connected)

	if state.remote.metricsEnabled {
		attrs := append(actor.SystemLabels(state.remote.actorSystem), attribute.String("destinationaddress", state.address))
		state.remote.metrics.RemoteEndpointConnectedCount.Add(context.Background(), 1, metric.WithAttributes(attrs...))
	}

	return nil
}

func (state *endpointWriter) sendEnvelopes(messages []interface{}, ctx actor.Context) {
	envelopes := make([]*MessageEnvelope, 0)

	// type name uniqueness map name string to type index
	typeNames := make(map[string]int32)
	typeNamesArr := make([]string, 0)

	targetNames := make(map[string]int32)
	targetNamesArr := make([]string, 0)

	senderNames := make(map[string]int32)
	senderNamesArr := make([]*actor.PID, 0)

	var (
		header   *MessageHeader
		typeID   int32
		targetID int32
		senderID int32
	)

	for _, item := range messages {
		switch unwrapped := item.(type) {
		case *EndpointTerminatedEvent, EndpointTerminatedEvent:
			state.remote.Logger().Debug("Handling array wrapped terminate event", slog.String("address", state.address), slog.Any("message", unwrapped))
			ctx.Stop(ctx.Self())
			return
		}

		// ensure the message is a remoteDeliver before proceeding
		rd, ok := item.(*remoteDeliver)
		if !ok {
			state.remote.Logger().Error("EndpointWriter received unknown message", slog.Any("message", item))
			continue
		}

		if state.stream == nil { // not connected yet since first connection attempt failed and we are waiting for the retry
			if rd.sender != nil {
				state.remote.actorSystem.Root.Send(rd.sender, &actor.DeadLetterResponse{Target: rd.target})
			} else {
				state.remote.actorSystem.EventStream.Publish(&actor.DeadLetterEvent{Message: rd.message, Sender: rd.sender, PID: rd.target})
			}
			continue
		}

		if rd.header == nil || rd.header.Length() == 0 {
			header = nil
		} else {
			header = &MessageHeader{
				HeaderData: rd.header.ToMap(),
			}
		}

		// if the message can be translated to a serialization representation, we do this here
		// this only apply to root level messages and never to nested child objects inside the message
		message := rd.message
		var err error
		if v, ok := message.(RootSerializable); ok {
			message, err = v.Serialize()
			if err != nil {
				state.remote.Logger().Error("EndpointWriter failed to serialize message", slog.String("address", state.address), slog.Any("error", err), slog.Any("message", v))
				continue
			}
		}

		serializerID := rd.serializerID
		if serializerID == -1 {
			serializerID = DefaultSerializerID
		}
		data, typeName, err := Serialize(message, serializerID)
		if err != nil {
			state.remote.Logger().Error("EndpointWriter failed to serialize message", slog.String("address", state.address), slog.Any("error", err), slog.Any("message", message))
			continue
		}

		if state.remote.metricsEnabled {
			attrs := append(actor.SystemLabels(state.remote.actorSystem), attribute.String("messagetype", typeName))
			state.remote.metrics.RemoteSerializedMessageCount.Add(context.Background(), 1, metric.WithAttributes(attrs...))
		}

		typeID, typeNamesArr = addToLookup(typeNames, typeName, typeNamesArr)
		targetID, targetNamesArr = addToTargetLookup(targetNames, rd.target, targetNamesArr)
		targetRequestID := rd.target.RequestId

		senderID, senderNamesArr = addToSenderLookup(senderNames, rd.sender, senderNamesArr)
		senderRequestID := uint32(0)
		if rd.sender != nil {
			senderRequestID = rd.sender.RequestId
		}

		envelopes = append(envelopes, &MessageEnvelope{
			MessageHeader:   header,
			MessageData:     data,
			Sender:          senderID,
			Target:          targetID,
			TypeId:          typeID,
			SerializerId:    serializerID,
			TargetRequestId: targetRequestID,
			SenderRequestId: senderRequestID,
		})
	}

	if len(envelopes) == 0 {
		return
	}

	start := time.Now()
	err := state.stream.Send(&RemoteMessage{
		MessageType: &RemoteMessage_MessageBatch{
			MessageBatch: &MessageBatch{
				TypeNames: typeNamesArr,
				Targets:   targetNamesArr,
				Senders:   senderNamesArr,
				Envelopes: envelopes,
			},
		},
	})

	if state.remote.metricsEnabled {
		attrs := append(actor.SystemLabels(state.remote.actorSystem), attribute.String("destinationaddress", state.address))
		state.remote.metrics.RemoteWriteDuration.Record(context.Background(), time.Since(start).Seconds(), metric.WithAttributes(attrs...))
	}

	if err != nil {
		state.remote.Logger().Debug("gRPC Failed to send", slog.String("address", state.address), slog.Any("error", err))
		// The batch may already have reached the peer. Do not replay it. Retire
		// this endpoint before local cleanup cancels the receive loop, which
		// deliberately ignores locally cancelled streams.
		state.publishTermination()
		ctx.Stop(ctx.Self())
	}
}

func addToLookup(lookup map[string]int32, name string, names []string) (int32, []string) {
	maxIdx := int32(len(lookup))
	id, ok := lookup[name]
	if !ok {
		lookup[name] = maxIdx
		id = maxIdx
		names = append(names, name)
	}
	return id, names
}

func addToTargetLookup(lookup map[string]int32, pid *actor.PID, targets []string) (int32, []string) {
	maxIdx := int32(len(lookup))
	key := pid.Address + "/" + pid.Id
	id, ok := lookup[key]
	if !ok {
		lookup[key] = maxIdx
		id = maxIdx
		targets = append(targets, pid.Id)
	}
	return id, targets
}

func addToSenderLookup(lookup map[string]int32, pid *actor.PID, senders []*actor.PID) (int32, []*actor.PID) {
	if pid == nil {
		return 0, senders
	}

	maxIdx := int32(len(lookup))
	key := pid.Address + "/" + pid.Id
	id, ok := lookup[key]
	if !ok {
		clone, _ := proto.Clone(pid).(*actor.PID)
		clone.RequestId = 0
		lookup[key] = maxIdx
		id = maxIdx
		senders = append(senders, clone)
	}
	return id + 1, senders
}

// Receive handles writer lifecycle events and outbound message batches.
func (state *endpointWriter) Receive(ctx actor.Context) {
	switch msg := ctx.Message().(type) {
	case *actor.Started:
		state.initialize(ctx)
	case *actor.Stopped:
		state.remote.Logger().Debug("EndpointWriter stopped", slog.String("address", state.address))
		state.closeClientConn()
	case *actor.Restarting:
		state.remote.Logger().Debug("EndpointWriter restarting", slog.String("address", state.address))
		state.closeClientConn()
	case *EndpointTerminatedEvent:
		state.remote.Logger().Info("EndpointWriter received EndpointTerminatedEvent, stopping", slog.String("address", state.address))
		ctx.Stop(ctx.Self())
	case []interface{}:
		state.sendEnvelopes(msg, ctx)
	case actor.SystemMessage, actor.AutoReceiveMessage:
		// ignore
	default:
		state.remote.Logger().Error("EndpointWriter received unknown message", slog.String("address", state.address), slog.Any("message", msg))
	}
}

func (state *endpointWriter) closeClientConn() {
	state.remote.Logger().Info("EndpointWriter closing client connection", slog.String("address", state.address))

	if state.conn != nil && state.remote.metricsEnabled {
		state.remote.metrics.RemoteEndpointDisconnectedCount.Add(context.Background(), 1, metric.WithAttributes(actor.SystemLabels(state.remote.actorSystem)...))
	}
	if state.stream != nil {
		err := state.stream.CloseSend()
		if err != nil {
			state.remote.Logger().Error("EndpointWriter error when closing the stream", slog.Any("error", err))
		}
		state.stream = nil
	}
	if state.streamCancel != nil {
		state.streamCancel()
		state.streamCancel = nil
	}
	if state.conn != nil {
		err := state.conn.Close()
		if err != nil {
			state.remote.Logger().Error("EndpointWriter error when closing the client conn", slog.Any("error", err))
		}
		state.conn = nil
	}
}
