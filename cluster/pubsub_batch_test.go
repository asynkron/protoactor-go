package cluster

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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
