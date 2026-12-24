package remote

import (
	"fmt"
	"sync"
	"sync/atomic"
)

var (
	// DefaultSerializerID is used when no specific serializer is requested.
	DefaultSerializerID int32
	serializersMu       sync.Mutex
	serializersSnapshot atomic.Pointer[[]Serializer]
)

func init() {
	RegisterSerializer(newProtoSerializer())
	RegisterSerializer(newJSONSerializer())
}

// RegisterSerializer registers a Serializer implementation.
func RegisterSerializer(serializer Serializer) {
	if serializer == nil {
		return
	}
	serializersMu.Lock()
	defer serializersMu.Unlock()
	var serializers []Serializer
	if current := serializersSnapshot.Load(); current != nil {
		serializers = *current
	}
	next := make([]Serializer, len(serializers)+1)
	copy(next, serializers)
	next[len(serializers)] = serializer
	serializersSnapshot.Store(&next)
}

func getSerializer(serializerID int32) (Serializer, error) {
	snap := serializersSnapshot.Load()
	if snap == nil {
		return nil, fmt.Errorf("serializerID %d out of range", serializerID)
	}
	list := *snap
	index := int(serializerID)
	if index < 0 || index >= len(list) {
		return nil, fmt.Errorf("serializerID %d out of range", serializerID)
	}
	return list[index], nil
}

// Serializer defines how messages are encoded and decoded.
type Serializer interface {
	Serialize(msg interface{}) ([]byte, error)
	Deserialize(typeName string, bytes []byte) (interface{}, error)
	GetTypeName(msg interface{}) (string, error)
}

// Serialize encodes a message using the specified serializer.
// An error is returned if the serializerID is out of range or serialization fails.
func Serialize(message interface{}, serializerID int32) ([]byte, string, error) {
	s, err := getSerializer(serializerID)
	if err != nil {
		return nil, "", err
	}

	res, err := s.Serialize(message)
	if err != nil {
		return nil, "", err
	}
	typeName, err := s.GetTypeName(message)
	if err != nil {
		return nil, "", err
	}
	return res, typeName, nil
}

// Deserialize decodes a message using the specified serializer.
// An error is returned if the serializerID is out of range or deserialization fails.
func Deserialize(message []byte, typeName string, serializerID int32) (interface{}, error) {
	s, err := getSerializer(serializerID)
	if err != nil {
		return nil, err
	}

	return s.Deserialize(typeName, message)
}

// RootSerializable is the root level in-process representation of a message
type RootSerializable interface {
	// Serialize returns the on-the-wire representation of the message
	//   Message -> IRootSerialized -> ByteString
	Serialize() (RootSerialized, error)
}

// RootSerialized is the root level on-the-wire representation of a message
type RootSerialized interface {
	// Deserialize returns the in-process representation of a message
	//   ByteString -> IRootSerialized -> Message
	Deserialize() (RootSerializable, error)
}
