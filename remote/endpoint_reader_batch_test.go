package remote

import (
	"errors"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type rejectedRoot struct{}

// Deserialize rejects this root representation after the wire codec succeeds.
func (*rejectedRoot) Deserialize() (RootSerializable, error) {
	return nil, errors.New("root conversion rejected")
}

type rejectedRootSerializer struct{}

// Deserialize supplies the independently failing root conversion fixture.
func (rejectedRootSerializer) Deserialize(string, []byte) (interface{}, error) {
	return &rejectedRoot{}, nil
}

// Serialize is unused by this inbound-only fixture.
func (rejectedRootSerializer) Serialize(interface{}) ([]byte, error) {
	return nil, errors.New("inbound-only serializer")
}

// GetTypeName is unused by this inbound-only fixture.
func (rejectedRootSerializer) GetTypeName(interface{}) (string, error) {
	return "test.rejectedRoot", nil
}

func TestEndpointReaderContinuesAfterCodecFailure(t *testing.T) {
	RegisterSerializer(rejectedRootSerializer{})
	rootSerializerID := int32(len(*serializersSnapshot.Load()) - 1)
	for _, test := range []struct {
		name, typeName string
		serializerID   int32
		data           []byte
	}{
		{"invalid protobuf", "remote.ActorPidRequest", 0, []byte{0xff}},
		{"unknown protobuf type", "unknown.Type", 0, nil},
		{"invalid JSON", "remote.ActorPidRequest", 1, []byte(`{`)},
		{"invalid serializer", "remote.ActorPidRequest", -1, nil},
		{"root conversion", "test.rejectedRoot", rootSerializerID, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			system := actor.NewActorSystem()
			t.Cleanup(system.Shutdown)
			receiver := &batchReceiver{}
			_, added := system.ProcessRegistry.Add(receiver, "target")
			require.True(t, added)
			reader := newEndpointReader(&Remote{actorSystem: system})
			batch := &MessageBatch{
				Targets: []string{"target"}, TypeNames: []string{"remote.ActorPidRequest", test.typeName},
				Envelopes: []*MessageEnvelope{
					{SerializerId: 1, MessageData: []byte(`{"name":"before"}`)},
					{TypeId: 1, SerializerId: test.serializerID, MessageData: test.data},
					{SerializerId: 1, MessageData: []byte(`{"name":"after"}`),
						MessageHeader: &MessageHeader{HeaderData: map[string]string{"trace": "preserved"}}},
				},
			}
			require.NoError(t, reader.onMessageBatch(batch))
			require.Len(t, receiver.deliveries, 2)
			_, before, _ := actor.UnwrapEnvelope(receiver.deliveries[0].message)
			require.IsType(t, &ActorPidRequest{}, before)
			require.Equal(t, "before", before.(*ActorPidRequest).Name)
			header, after, _ := actor.UnwrapEnvelope(receiver.deliveries[1].message)
			require.IsType(t, &ActorPidRequest{}, after)
			require.Equal(t, "after", after.(*ActorPidRequest).Name)
			require.Equal(t, "preserved", header.Get("trace"))
		})
	}
}

// batchDelivery records the receiving process boundary without an actor mailbox
// or network, so rejection, delivery order and metadata need no timing assumptions.
type batchDelivery struct {
	target  *actor.PID
	message interface{}
}

type batchReceiver struct {
	deliveries []batchDelivery
}

// SendUserMessage records the message delivered by the reader.
func (p *batchReceiver) SendUserMessage(pid *actor.PID, message interface{}) {
	p.deliveries = append(p.deliveries, batchDelivery{target: pid, message: message})
}

// SendSystemMessage records system deliveries at the same receiving boundary.
func (p *batchReceiver) SendSystemMessage(pid *actor.PID, message interface{}) {
	p.deliveries = append(p.deliveries, batchDelivery{target: pid, message: message})
}

// Stop satisfies the process contract; these tests do not stop actors.
func (*batchReceiver) Stop(*actor.PID) {}

func TestEndpointReaderRejectsInvalidBatchReferences(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*MessageBatch) *MessageBatch
		field  string
	}{
		{"nil batch", func(*MessageBatch) *MessageBatch { return nil }, "batch"},
		{"nil envelope", func(b *MessageBatch) *MessageBatch { b.Envelopes[0] = nil; return b }, "envelope"},
		{"empty targets", func(b *MessageBatch) *MessageBatch { b.Targets = nil; return b }, "target"},
		{"negative target", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].Target = -1; return b }, "target"},
		{"upper target", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].Target = 1; return b }, "target"},
		{"maximum target", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].Target = 1<<31 - 1; return b }, "target"},
		{"empty types", func(b *MessageBatch) *MessageBatch { b.TypeNames = nil; return b }, "type"},
		{"negative type", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].TypeId = -1; return b }, "type"},
		{"upper type", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].TypeId = 1; return b }, "type"},
		{"maximum type", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].TypeId = 1<<31 - 1; return b }, "type"},
		{"empty senders", func(b *MessageBatch) *MessageBatch { b.Senders = nil; return b }, "sender"},
		{"negative sender", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].Sender = -1; return b }, "sender"},
		{"upper sender", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].Sender = 2; return b }, "sender"},
		{"maximum sender", func(b *MessageBatch) *MessageBatch { b.Envelopes[0].Sender = 1<<31 - 1; return b }, "sender"},
		{"nil sender", func(b *MessageBatch) *MessageBatch { b.Senders[0] = nil; return b }, "sender"},
		{"nil sender with request", func(b *MessageBatch) *MessageBatch {
			b.Senders[0] = nil
			b.Envelopes[0].SenderRequestId = 42
			return b
		}, "sender"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			system := actor.NewActorSystem()
			t.Cleanup(system.Shutdown)
			receiver := &batchReceiver{}
			_, added := system.ProcessRegistry.Add(receiver, "target")
			require.True(t, added)
			reader := newEndpointReader(&Remote{actorSystem: system})
			batch := tt.mutate(&MessageBatch{
				Targets:   []string{"target"},
				TypeNames: []string{"remote.ActorPidRequest"},
				Senders:   []*actor.PID{actor.NewPID("peer", "sender")},
				Envelopes: []*MessageEnvelope{{
					Sender: 1, SerializerId: 1,
					MessageData: []byte(`{"name":"rejected","kind":"worker"}`),
				}},
			})

			// A panic fails this test directly; an error must identify the bad reference.
			require.ErrorContains(t, reader.onMessageBatch(batch), tt.field)
			assert.Empty(t, receiver.deliveries, "malformed envelopes must not reach a process")
		})
	}
}

func TestEndpointReaderDeliversBatchMetadata(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	receiver := &batchReceiver{}
	for _, id := range []string{"first-target", "last-target"} {
		_, added := system.ProcessRegistry.Add(receiver, id)
		require.True(t, added)
	}
	reader := newEndpointReader(&Remote{actorSystem: system})
	batch := &MessageBatch{
		Targets:   []string{"first-target", "last-target"},
		TypeNames: []string{"unused.Type", "remote.ActorPidRequest"},
		Senders:   []*actor.PID{actor.NewPID("peer", "first-sender"), actor.NewPID("peer", "last-sender")},
		Envelopes: []*MessageEnvelope{
			{Target: 1, TargetRequestId: 21, Sender: 1, SenderRequestId: 11, TypeId: 1, SerializerId: 1,
				MessageHeader: &MessageHeader{HeaderData: map[string]string{"trace": "one"}},
				MessageData:   []byte(`{"name":"one","kind":"worker"}`)},
			{Target: 0, TargetRequestId: 22, Sender: 1, TypeId: 1, SerializerId: 1,
				MessageData: []byte(`{"name":"two","kind":"worker"}`)},
			{Target: 1, TargetRequestId: 23, Sender: 2, SenderRequestId: 12, TypeId: 1, SerializerId: 1,
				MessageData: []byte(`{"name":"three","kind":"worker"}`)},
			{Target: 0, TargetRequestId: 24, SenderRequestId: 99, TypeId: 1, SerializerId: 1,
				MessageData: []byte(`{"name":"four","kind":"worker"}`)},
		},
	}
	require.NoError(t, reader.onMessageBatch(batch))
	// An absent sender table is also valid when the envelope uses sender zero.
	require.NoError(t, reader.onMessageBatch(&MessageBatch{
		Targets: []string{"first-target"}, TypeNames: []string{"remote.ActorPidRequest"},
		Envelopes: []*MessageEnvelope{{SerializerId: 1,
			MessageHeader: &MessageHeader{HeaderData: map[string]string{"trace": "five"}},
			MessageData:   []byte(`{"name":"five","kind":"worker"}`)}},
	}))
	require.Len(t, receiver.deliveries, 5)

	want := []struct {
		name, target, sender, trace  string
		targetRequest, senderRequest uint32
	}{
		{"one", "last-target", "first-sender", "one", 21, 11},
		{"two", "first-target", "first-sender", "", 22, 0},
		{"three", "last-target", "last-sender", "", 23, 12},
		{"four", "first-target", "", "", 24, 0},
		{"five", "first-target", "", "five", 0, 0},
	}
	for i, expected := range want {
		delivery := receiver.deliveries[i]
		assert.Equal(t, system.Address(), delivery.target.Address)
		assert.Equal(t, expected.target, delivery.target.Id)
		assert.Equal(t, expected.targetRequest, delivery.target.RequestId)
		header, message, sender := actor.UnwrapEnvelope(delivery.message)
		request, ok := message.(*ActorPidRequest)
		require.True(t, ok)
		assert.Equal(t, expected.name, request.Name)
		assert.Equal(t, "worker", request.Kind)
		if header == nil {
			assert.Empty(t, expected.trace)
		} else {
			assert.Equal(t, expected.trace, header.Get("trace"))
		}
		if expected.sender == "" {
			assert.Nil(t, sender)
		} else {
			require.NotNil(t, sender)
			assert.Equal(t, "peer", sender.Address)
			assert.Equal(t, expected.sender, sender.Id)
			assert.Equal(t, expected.senderRequest, sender.RequestId)
		}
	}
	assert.Zero(t, batch.Senders[0].RequestId, "per-envelope requests must not mutate the sender table")
	assert.Zero(t, batch.Senders[1].RequestId)
	require.NoError(t, reader.onMessageBatch(&MessageBatch{}), "empty batches are harmless")
}

// TestEndpointReaderRestoresDotNetSenderAddress checks decoded process deliveries
// from a batch using Proto.Remote's compressed local-sender representation.
func TestEndpointReaderRestoresDotNetSenderAddress(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	receiver := &batchReceiver{}
	_, added := system.ProcessRegistry.Add(receiver, "target")
	require.True(t, added)
	reader := newEndpointReader(&Remote{actorSystem: system})
	batch := &MessageBatch{
		Targets:   []string{"target"},
		TypeNames: []string{"actor.PID"},
		Senders:   []*actor.PID{actor.NewPID("", "caller"), actor.NewPID("forwarder:2", "forwarded")},
		Envelopes: []*MessageEnvelope{
			{Sender: 1, SenderRequestId: 23, TargetRequestId: 41, MessageData: []byte{0x12, 0x01, 'a'}},
			{Sender: 1, TargetRequestId: 42, MessageData: []byte{0x12, 0x01, 'b'}},
			{Sender: 2, SenderRequestId: 55, TargetRequestId: 43, MessageData: []byte{0x12, 0x01, 'c'}},
			{SenderRequestId: 99, TargetRequestId: 44, MessageData: []byte{0x12, 0x01, 'd'}},
		},
	}
	// Literal protobuf payloads use actor.PID.Id field 2. Serializer 0 is
	// protobuf on both runtimes; no producer under test constructs the inputs.
	require.NoError(t, reader.handleMessageBatch(batch, &ServerConnection{Address: "peer:1"}))
	require.Len(t, receiver.deliveries, 4)
	wantSenders := []*actor.PID{
		{Address: "peer:1", Id: "caller", RequestId: 23},
		{Address: "peer:1", Id: "caller"},
		{Address: "forwarder:2", Id: "forwarded", RequestId: 55},
		nil,
	}
	for i, delivery := range receiver.deliveries {
		require.Equal(t, system.Address(), delivery.target.Address)
		require.Equal(t, "target", delivery.target.Id)
		require.Equal(t, uint32(41+i), delivery.target.RequestId)
		_, message, sender := actor.UnwrapEnvelope(delivery.message)
		payload, ok := message.(*actor.PID)
		require.True(t, ok)
		require.Equal(t, []string{"a", "b", "c", "d"}[i], payload.Id)
		require.True(t, wantSenders[i].Equal(sender), "delivery %d sender: %v", i, sender)
	}
	require.Empty(t, batch.Senders[0].Address, "peer address restoration must not mutate the sender table")
	require.Zero(t, batch.Senders[0].RequestId)
	require.Equal(t, "forwarder:2", batch.Senders[1].Address)
	require.Zero(t, batch.Senders[1].RequestId)
}
