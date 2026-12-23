package cluster

import (
	"errors"
	"fmt"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
	"google.golang.org/protobuf/proto"
)

var (
	_ remote.RootSerializable = (*PubSubBatch)(nil)
	_ remote.RootSerializable = (*DeliverBatchRequest)(nil)
	_ remote.RootSerializable = (*PubSubAutoRespondBatch)(nil)

	_ remote.RootSerialized = (*PubSubBatchTransport)(nil)
	_ remote.RootSerialized = (*DeliverBatchRequestTransport)(nil)
	_ remote.RootSerialized = (*PubSubAutoRespondBatchTransport)(nil)
)

// PubSubBatch contains ordered protobuf messages to publish to a topic.
type PubSubBatch struct {
	Envelopes []proto.Message
}

// Serialize converts a PubSubBatch to a PubSubBatchTransport.
func (b *PubSubBatch) Serialize() (remote.RootSerialized, error) {
	if b == nil {
		return nil, errors.New("nil PubSubBatch")
	}
	batch := &PubSubBatchTransport{
		TypeNames: make([]string, 0),
		Envelopes: make([]*PubSubEnvelope, 0, len(b.Envelopes)),
	}

	for _, envelope := range b.Envelopes {
		if envelope == nil || !envelope.ProtoReflect().IsValid() {
			return nil, errors.New("nil pubsub message")
		}
		const serializerID = 0 // PubSub always writes protobuf messages.
		messageData, typeName, err := remote.Serialize(envelope, serializerID)
		if err != nil {
			return nil, err
		}
		typeIndex := -1
		for i, t := range batch.TypeNames {
			if t == typeName {
				typeIndex = i
				break
			}
		}
		if typeIndex == -1 {
			batch.TypeNames = append(batch.TypeNames, typeName)
			typeIndex = len(batch.TypeNames) - 1
		}
		batch.Envelopes = append(batch.Envelopes, &PubSubEnvelope{
			MessageData:  messageData,
			TypeId:       int32(typeIndex),
			SerializerId: serializerID,
		})
	}
	return batch, nil
}

// Deserialize converts a PubSubBatchTransport to a PubSubBatch.
func (t *PubSubBatchTransport) Deserialize() (remote.RootSerializable, error) {
	if t == nil {
		return nil, errors.New("nil PubSubBatchTransport")
	}
	b := &PubSubBatch{
		Envelopes: make([]proto.Message, 0, len(t.Envelopes)),
	}

	for _, envelope := range t.Envelopes {
		if envelope == nil {
			return nil, errors.New("nil PubSubEnvelope")
		}
		if envelope.TypeId < 0 || int(envelope.TypeId) >= len(t.TypeNames) {
			return nil, fmt.Errorf("pubsub type id %d out of range", envelope.TypeId)
		}
		message, err := remote.Deserialize(envelope.MessageData, t.TypeNames[envelope.TypeId], envelope.SerializerId)
		if err != nil {
			return nil, err
		}
		protoMessage, ok := message.(proto.Message)
		if !ok || protoMessage == nil || !protoMessage.ProtoReflect().IsValid() {
			return nil, fmt.Errorf("invalid pubsub protobuf message of type %T", message)
		}

		b.Envelopes = append(b.Envelopes, protoMessage)
	}
	return b, nil
}

// DeliverBatchRequest forwards a topic batch to subscribers on one member.
type DeliverBatchRequest struct {
	Subscribers *Subscribers
	PubSubBatch *PubSubBatch
	Topic       string
}

// Serialize converts a delivery request to its protobuf transport.
func (d *DeliverBatchRequest) Serialize() (remote.RootSerialized, error) {
	if d == nil || d.PubSubBatch == nil {
		return nil, errors.New("nil DeliverBatchRequest batch")
	}
	if d.Subscribers == nil {
		return nil, errors.New("missing delivery subscribers")
	}
	rs, err := d.PubSubBatch.Serialize()
	if err != nil {
		return nil, err
	}

	return &DeliverBatchRequestTransport{
		Subscribers: d.Subscribers,
		Batch:       rs.(*PubSubBatchTransport),
		Topic:       d.Topic,
	}, nil
}

// Deserialize reconstructs a delivery request from its protobuf transport.
func (t *DeliverBatchRequestTransport) Deserialize() (remote.RootSerializable, error) {
	if t == nil {
		return nil, errors.New("nil DeliverBatchRequestTransport")
	}
	if t.Batch == nil {
		return nil, errors.New("nil DeliverBatchRequestTransport batch")
	}
	if t.Subscribers == nil {
		return nil, errors.New("missing delivery subscribers")
	}
	rs, err := t.Batch.Deserialize()
	if err != nil {
		return nil, err
	}

	return &DeliverBatchRequest{
		Subscribers: t.Subscribers,
		PubSubBatch: rs.(*PubSubBatch),
		Topic:       t.Topic,
	}, nil
}

var _ actor.MessageBatch = (*PubSubAutoRespondBatch)(nil)

// PubSubAutoRespondBatch unrolls messages into a subscriber mailbox with an automatic response.
type PubSubAutoRespondBatch struct {
	Envelopes []proto.Message
}

// Serialize converts a PubSubAutoRespondBatch to a PubSubAutoRespondBatchTransport.
func (b *PubSubAutoRespondBatch) Serialize() (remote.RootSerialized, error) {
	if b == nil {
		return nil, errors.New("nil PubSubAutoRespondBatch")
	}
	batch := &PubSubBatch{Envelopes: b.Envelopes}

	rs, err := batch.Serialize()
	if err != nil {
		return nil, err
	}

	return &PubSubAutoRespondBatchTransport{
		TypeNames: rs.(*PubSubBatchTransport).TypeNames,
		Envelopes: rs.(*PubSubBatchTransport).Envelopes,
	}, nil
}

// GetAutoResponse returns a PublishResponse.
func (b *PubSubAutoRespondBatch) GetAutoResponse(_ actor.Context) interface{} {
	return &PublishResponse{
		Status: PublishStatus_Ok,
	}
}

// GetMessages returns the message.
func (b *PubSubAutoRespondBatch) GetMessages() []interface{} {
	messages := make([]interface{}, 0, len(b.Envelopes))
	for _, envelope := range b.Envelopes {
		messages = append(messages, envelope)
	}
	return messages
}

// Deserialize converts a PubSubAutoRespondBatchTransport to a PubSubAutoRespondBatch.
func (t *PubSubAutoRespondBatchTransport) Deserialize() (remote.RootSerializable, error) {
	if t == nil {
		return nil, errors.New("nil PubSubAutoRespondBatchTransport")
	}
	batch := &PubSubBatchTransport{
		TypeNames: t.TypeNames,
		Envelopes: t.Envelopes,
	}
	rs, err := batch.Deserialize()
	if err != nil {
		return nil, err
	}

	return &PubSubAutoRespondBatch{
		Envelopes: rs.(*PubSubBatch).Envelopes,
	}, nil
}
