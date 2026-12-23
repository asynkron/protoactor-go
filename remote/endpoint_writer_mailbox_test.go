package remote

import (
	"io"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Only the transport is replaced; the real mailbox, actor context and writer
// serialize the messages that arrive through RootContext's sender middleware.
type recordingWriterStream struct {
	grpc.ClientStream
	messages []*RemoteMessage
}

func (s *recordingWriterStream) Send(message *RemoteMessage) error {
	s.messages = append(s.messages, message)
	return nil
}

func (*recordingWriterStream) Recv() (*RemoteMessage, error) { return nil, io.EOF }
func (*recordingWriterStream) CloseSend() error              { return nil }

func newMailboxWriter(t *testing.T) (*actor.ActorSystem, actor.Mailbox, *actor.PID, *recordingWriterStream) {
	t.Helper()
	system := actor.NewActorSystem()
	stream := &recordingWriterStream{}
	writer := &endpointWriter{
		remote: NewRemote(system, Configure("localhost", 0)),
		stream: stream,
	}
	mailbox := endpointWriterMailboxProducer(2, 4)()
	props := actor.PropsFromFunc(func(ctx actor.Context) {
		// Supply an already-connected transport instead of opening a socket.
		if _, ok := ctx.Message().(*actor.Started); !ok {
			writer.Receive(ctx)
		}
	}, actor.WithMailbox(func() actor.Mailbox { return mailbox }),
		actor.WithDispatcher(actor.NewSynchronizedDispatcher(100)))
	pid := system.Root.Spawn(props)
	t.Cleanup(func() { system.Root.Stop(pid) })
	return system, mailbox, pid, stream
}

func writerSenderMiddleware(next actor.SenderFunc) actor.SenderFunc {
	return func(ctx actor.SenderContext, target *actor.PID, envelope *actor.MessageEnvelope) {
		envelope.SetHeader("transport", "outer")
		envelope.Sender = actor.NewPID("outer", "sender")
		next(ctx, target, envelope)
	}
}

func TestEndpointWriterMailboxDeliversWithSenderMiddleware(t *testing.T) {
	previousDefault := DefaultSerializerID
	DefaultSerializerID = 1
	t.Cleanup(func() { DefaultSerializerID = previousDefault })
	system, mailbox, pid, stream := newMailboxWriter(t)
	root := system.Root.Copy().WithSenderMiddleware(writerSenderMiddleware)
	header := actor.WrapEnvelope(nil)
	header.SetHeader("delivery", "inner")
	deliveries := []*remoteDeliver{
		{message: actor.NewPID("payload", "raw"), target: &actor.PID{Address: "remote", Id: "target", RequestId: 11}},
		{message: actor.NewPID("payload", "middleware"), target: &actor.PID{Address: "remote", Id: "target", RequestId: 12},
			sender: &actor.PID{Address: "local", Id: "sender", RequestId: 21}, header: header.Header, serializerID: 1},
		{message: actor.NewPID("payload", "explicit-envelope"), target: &actor.PID{Address: "remote", Id: "target", RequestId: 13}, serializerID: -1},
	}

	// Suspend/resume forms deterministic mixed batches, without timing assumptions.
	mailbox.PostSystemMessage(&actor.SuspendMailbox{})
	system.Root.Send(pid, deliveries[0])
	root.Send(pid, deliveries[1])
	// A codec error and an invalid ID must not poison later deliveries or their metadata.
	root.Send(pid, &remoteDeliver{message: "invalid protobuf", target: deliveries[0].target})
	root.Send(pid, &remoteDeliver{message: deliveries[0].message, target: deliveries[0].target, serializerID: -2})
	root.Send(pid, actor.WrapEnvelope(deliveries[2]))
	require.Empty(t, stream.messages)
	mailbox.PostSystemMessage(&actor.ResumeMailbox{})

	require.Len(t, stream.messages, 2)
	require.Len(t, stream.messages[0].GetMessageBatch().Envelopes, 2)
	require.Len(t, stream.messages[1].GetMessageBatch().Envelopes, 1)
	index := 0
	for _, message := range stream.messages {
		batch := message.GetMessageBatch()
		for _, envelope := range batch.Envelopes {
			delivery := deliveries[index]
			// Decode independently of the remoting serializer registry: the bytes and
			// envelope ID must both match the requested wire format.
			expectedID := []int32{0, 1, 1}[index]
			require.Equal(t, expectedID, envelope.SerializerId)
			require.Equal(t, "actor.PID", batch.TypeNames[envelope.TypeId])
			decoded := &actor.PID{}
			var err error
			if expectedID == 0 {
				err = proto.Unmarshal(envelope.MessageData, decoded)
			} else {
				err = protojson.Unmarshal(envelope.MessageData, decoded)
			}
			require.NoError(t, err)
			require.True(t, proto.Equal(delivery.message.(*actor.PID), decoded))
			require.Equal(t, delivery.target.Id, batch.Targets[envelope.Target])
			require.Equal(t, delivery.target.RequestId, envelope.TargetRequestId)
			if delivery.sender == nil {
				require.Zero(t, envelope.Sender)
				require.Zero(t, envelope.SenderRequestId)
			} else {
				require.Positive(t, envelope.Sender)
				sender := batch.Senders[envelope.Sender-1]
				require.Equal(t, delivery.sender.Address, sender.Address)
				require.Equal(t, delivery.sender.Id, sender.Id)
				require.Zero(t, sender.RequestId)
				require.Equal(t, delivery.sender.RequestId, envelope.SenderRequestId)
			}
			if delivery.header == nil {
				require.Nil(t, envelope.MessageHeader)
			} else {
				require.Equal(t, map[string]string{"delivery": "inner"}, envelope.MessageHeader.HeaderData)
			}
			index++
		}
	}
	require.Equal(t, len(deliveries), index)
}

func TestEndpointWriterMailboxHandlesWrappedTermination(t *testing.T) {
	for _, test := range []struct {
		name    string
		message interface{}
	}{
		{"pointer", &EndpointTerminatedEvent{Address: "remote"}},
		{"value", EndpointTerminatedEvent{Address: "remote"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			system, _, pid, stream := newMailboxWriter(t)
			root := system.Root.Copy().WithSenderMiddleware(writerSenderMiddleware)
			root.Send(pid, test.message)
			_, exists := system.ProcessRegistry.Get(pid)
			require.False(t, exists, "wrapped endpoint termination must stop the writer")
			require.Empty(t, stream.messages)
		})
	}
}
