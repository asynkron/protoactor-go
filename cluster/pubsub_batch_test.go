package cluster

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestDeliverBatchRequiresSubscribers(t *testing.T) {
	request := &DeliverBatchRequest{
		Topic:       "orders",
		PubSubBatch: &PubSubBatch{Envelopes: []proto.Message{&PublishResponse{}}},
	}
	_, err := request.Serialize()
	require.ErrorContains(t, err, "subscribers")
	_, err = (&DeliverBatchRequestTransport{Batch: &PubSubBatchTransport{}}).Deserialize()
	require.ErrorContains(t, err, "subscribers")

	// A present but empty list is a valid no-op.
	request.Subscribers = &Subscribers{}
	wire, err := request.Serialize()
	require.NoError(t, err)
	decoded, err := wire.Deserialize()
	require.NoError(t, err)
	got := decoded.(*DeliverBatchRequest)
	require.NotNil(t, got.Subscribers)
	require.Equal(t, request.Topic, got.Topic)
	require.Len(t, got.PubSubBatch.Envelopes, 1)
	require.True(t, proto.Equal(request.PubSubBatch.Envelopes[0], got.PubSubBatch.Envelopes[0]))
}

func TestPubSubBatchRejectsNilMessages(t *testing.T) {
	for _, message := range []proto.Message{nil, (*PublishResponse)(nil)} {
		_, err := (&PubSubBatch{Envelopes: []proto.Message{message}}).Serialize()
		require.Error(t, err)
	}
}

func TestPubSubBatchTransport_MalformedInputsReturnErrorWithoutPanic(t *testing.T) {
	var nilBatch *PubSubBatchTransport
	_, err := nilBatch.Deserialize()
	assert.Error(t, err)

	// Nil envelope.
	_, err = (&PubSubBatchTransport{
		TypeNames: []string{"cluster.PublishResponse"},
		Envelopes: []*PubSubEnvelope{nil},
	}).Deserialize()
	assert.Error(t, err)

	// Out-of-bounds TypeId.
	for _, id := range []int32{-1, 1} {
		_, err = (&PubSubBatchTransport{
			TypeNames: []string{"cluster.PublishResponse"},
			Envelopes: []*PubSubEnvelope{{TypeId: id}},
		}).Deserialize()
		assert.Error(t, err)
	}

	// Non-proto.Message returned by jsonSerializer (SerializerId=1) for unknown typeName must return error, not panic.
	assert.NotPanics(t, func() {
		_, err = (&PubSubBatchTransport{
			TypeNames: []string{"nonexistent.CustomType"},
			Envelopes: []*PubSubEnvelope{{
				TypeId:       0,
				SerializerId: 1,
				MessageData:  []byte(`{"hello":"world"}`),
			}},
		}).Deserialize()
		assert.Error(t, err)
	})

	// Nil DeliverBatchRequestTransport / nil Batch.
	var nilDeliver *DeliverBatchRequestTransport
	_, err = nilDeliver.Deserialize()
	assert.Error(t, err)

	_, err = (&DeliverBatchRequestTransport{Batch: nil}).Deserialize()
	assert.Error(t, err)

	_, err = (&DeliverBatchRequest{PubSubBatch: nil}).Serialize()
	assert.Error(t, err)

	var nilAuto *PubSubAutoRespondBatchTransport
	_, err = nilAuto.Deserialize()
	assert.Error(t, err)
}
