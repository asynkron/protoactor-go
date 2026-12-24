package remote

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestJsonSerializer_round_trip(t *testing.T) {
	m := &ActorPidRequest{
		Kind: "abc",
		Name: "def",
	}
	b, typeName, err := Serialize(m, 1)
	require.NoError(t, err)

	res, err := Deserialize(b, typeName, 1)
	require.NoError(t, err)

	typed, ok := res.(*ActorPidRequest)
	require.True(t, ok)
	assert.Equal(t, "remote.ActorPidRequest", typeName)
	assert.True(t, proto.Equal(m, typed))
}

func TestJsonSerializer_Serialize_PID_raw(t *testing.T) {
	system := actor.NewActorSystem()
	m, err := system.Root.SpawnNamed(actor.PropsFromFunc(func(actor.Context) {}), "actorpid")
	require.NoError(t, err)

	b, typeName, err := Serialize(m, 1)
	require.NoError(t, err)
	assert.Equal(t, "actor.PID", typeName)
	assert.JSONEq(t, `{"Address":"nonhost","Id":"actorpid"}`, string(b))
}

func TestJsonSerializer_Serialize_PID(t *testing.T) {
	system := actor.NewActorSystem()
	m := system.NewLocalPID("foo")
	b, typeName, err := Serialize(m, 1)
	require.NoError(t, err)

	res, err := Deserialize(b, typeName, 1)
	require.NoError(t, err)

	typed, ok := res.(*actor.PID)
	require.True(t, ok)
	assert.Equal(t, "actor.PID", typeName)
	assert.True(t, m.Equal(typed))
}

func TestJsonSerializer_DiscardUnknownFields(t *testing.T) {
	res, err := Deserialize([]byte(`{"Address":"nonhost","Id":"foo","UnknownField":"bar"}`), "actor.PID", 1)
	require.NoError(t, err)

	typed, ok := res.(*actor.PID)
	require.True(t, ok)
	assert.Equal(t, "nonhost", typed.Address)
	assert.Equal(t, "foo", typed.Id)
}

func TestJsonSerializer_UnknownTypeFallsBackToJSONMessage(t *testing.T) {
	raw := `{"foo":"bar"}`
	res, err := Deserialize([]byte(raw), "unknown.CustomMessage", 1)
	require.NoError(t, err)

	msg, ok := res.(*JSONMessage)
	require.True(t, ok)
	assert.Equal(t, "unknown.CustomMessage", msg.TypeName)
	assert.Equal(t, raw, msg.JSON)

	b, typeName, err := Serialize(msg, 1)
	require.NoError(t, err)
	assert.Equal(t, "unknown.CustomMessage", typeName)
	assert.Equal(t, raw, string(b))
}

func TestJsonSerializer_InvalidInput(t *testing.T) {
	_, _, err := Serialize("not-a-proto", 1)
	assert.Error(t, err)

	_, err = Deserialize([]byte(`{invalid-json`), "actor.PID", 1)
	assert.Error(t, err)
}

func TestJsonSerializer_NilJSONMessage(t *testing.T) {
	var message *JSONMessage

	t.Run("Serialize", func(t *testing.T) {
		_, _, err := Serialize(message, 1)
		require.Error(t, err)
	})

	t.Run("GetTypeName", func(t *testing.T) {
		_, err := newJSONSerializer().GetTypeName(message)
		require.Error(t, err)
	})
}

func TestProtobufSerializer_Serialize_PID(t *testing.T) {
	system := actor.NewActorSystem()
	m := system.NewLocalPID("foo")
	b, typeName, err := Serialize(m, 0)
	require.NoError(t, err)
	res, err := Deserialize(b, typeName, 0)
	require.NoError(t, err)

	typed, ok := res.(*actor.PID)
	require.True(t, ok)
	assert.Equal(t, "actor.PID", typeName)
	assert.True(t, m.Equal(typed))
}

func TestSerialize_InvalidSerializerID(t *testing.T) {
	_, _, err := Serialize("msg", int32(len(*serializersSnapshot.Load())))
	assert.Error(t, err)
}

func TestDeserialize_InvalidSerializerID(t *testing.T) {
	_, err := Deserialize([]byte("{}"), "", int32(len(*serializersSnapshot.Load())))
	assert.Error(t, err)
}

// TestProtobufSerializer_Deserialize_InvalidType ensures an error is returned when the message type is unknown.
func TestProtobufSerializer_Deserialize_InvalidType(t *testing.T) {
	_, err := Deserialize([]byte{}, "unknown.Type", 0)
	assert.Error(t, err)
}
