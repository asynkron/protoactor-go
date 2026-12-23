package stream_test

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/stream"
)

func TestReceiveFromTypedStream(t *testing.T) {
	system := actor.NewActorSystem()
	s := stream.NewTypedStream[string](system)
	assertStreamDelivery(t, system, s, []interface{}{42}, []string{"hello", "you"})
}

func TestReceiveFromAnyTypedStream(t *testing.T) {
	system := actor.NewActorSystem()
	s := stream.NewTypedStream[interface{}](system)
	assertStreamDelivery(t, system, s, nil, []interface{}{"hello", 42})
}

func TestTypedStreamClose(t *testing.T) {
	assertStreamShutdown(t, stream.NewTypedStream[string], "pending")
}
