package protozip

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
)

func TestZipkinTracer_NilHeaderDoesNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	called := false
	mw := ZipkinTracer(func(_ actor.SenderContext, _ *actor.PID, _ *actor.MessageEnvelope) {
		called = true
	})

	assert.NotPanics(t, func() {
		mw(sys.Root, actor.NewPID("nonhost", "target"), actor.WrapEnvelope("hello"))
	})
	assert.True(t, called)
}
