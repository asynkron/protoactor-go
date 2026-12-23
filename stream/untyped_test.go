package stream_test

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/stream"
)

func TestReceiveFromStream(t *testing.T) {
	system := actor.NewActorSystem()
	s := stream.NewUntypedStream(system)
	assertStreamDelivery(t, system, s, nil, []interface{}{"hello", 42})
}

func TestUntypedStreamClose(t *testing.T) {
	assertStreamShutdown(t, stream.NewUntypedStream, interface{}("pending"))
}
