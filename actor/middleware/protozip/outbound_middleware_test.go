package protozip

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
)

type nilHeaderSenderContext struct {
	actor.SenderContext
}

func (nilHeaderSenderContext) MessageHeader() actor.ReadonlyMessageHeader {
	return nil
}

func TestZipkinTracer_NilHeaderAndNilEnvelopeDoNotPanic(t *testing.T) {
	sys := actor.NewActorSystem()
	called := 0
	mw := ZipkinTracer(func(_ actor.SenderContext, _ *actor.PID, _ *actor.MessageEnvelope) {
		called++
	})

	// Context returning nil MessageHeader must not panic.
	assert.NotPanics(t, func() {
		mw(nilHeaderSenderContext{SenderContext: sys.Root}, actor.NewPID("nonhost", "target"), actor.WrapEnvelope("hello"))
	})

	// Nil envelope must not panic.
	assert.NotPanics(t, func() {
		mw(sys.Root, actor.NewPID("nonhost", "target"), nil)
	})

	assert.Equal(t, 2, called)
}
