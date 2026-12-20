package remote

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

type jsonSerializer struct {
	marshaler   protojson.MarshalOptions
	unmarshaler protojson.UnmarshalOptions
}

func newJSONSerializer() Serializer {
	return &jsonSerializer{
		marshaler: protojson.MarshalOptions{},
		unmarshaler: protojson.UnmarshalOptions{
			DiscardUnknown: true,
		},
	}
}

func (j *jsonSerializer) Serialize(msg interface{}) ([]byte, error) {
	switch message := msg.(type) {
	case *JSONMessage:
		return []byte(message.JSON), nil
	case proto.Message:
		return j.marshaler.Marshal(message)
	default:
		return nil, fmt.Errorf("msg must be proto.Message")
	}
}

func (j *jsonSerializer) Deserialize(typeName string, b []byte) (interface{}, error) {
	mt, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(typeName))
	if errors.Is(err, protoregistry.NotFound) {
		return &JSONMessage{
			TypeName: typeName,
			JSON:     string(b),
		}, nil
	}
	if err != nil {
		return nil, err
	}

	instance := mt.New().Interface()
	if err := j.unmarshaler.Unmarshal(b, instance); err != nil {
		return nil, err
	}

	return instance, nil
}

func (j *jsonSerializer) GetTypeName(msg interface{}) (string, error) {
	switch message := msg.(type) {
	case *JSONMessage:
		return message.TypeName, nil
	case proto.Message:
		return string(proto.MessageName(message)), nil
	default:
		return "", fmt.Errorf("msg must be proto.Message")
	}
}
