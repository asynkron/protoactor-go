package stream

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

// UntypedStream converts application actor messages into an unbuffered channel.
type UntypedStream struct {
	c           chan interface{}
	pid         *actor.PID
	actorSystem *actor.ActorSystem
	done        chan struct{}
	closeOnce   sync.Once
}

// C returns the underlying receive-only channel.
func (s *UntypedStream) C() <-chan interface{} {
	return s.c
}

// PID returns the PID of the backing actor.
func (s *UntypedStream) PID() *actor.PID {
	return s.pid
}

// Close releases blocked delivery, waits for the backing actor to terminate, and
// closes the output. Pending messages may be discarded, and concurrent receives
// may complete during shutdown. Repeated and concurrent calls are safe; after
// Close returns, the output is closed. Do not call Close from the backing actor's
// receiver middleware, since it waits for that actor.
func (s *UntypedStream) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		stopStream(s.actorSystem, s.pid)
		close(s.c)
	})
}

// NewUntypedStream spawns an actor that forwards messages to an unbuffered channel,
// excluding actor lifecycle and system messages. Close the stream when finished.
// The actor mailbox can accumulate messages while delivery is blocked.
func NewUntypedStream(actorSystem *actor.ActorSystem) *UntypedStream {
	c := make(chan interface{})
	done := make(chan struct{})

	props := actor.PropsFromFunc(func(ctx actor.Context) {
		switch msg := ctx.Message().(type) {
		case actor.AutoReceiveMessage, actor.SystemMessage:
			// Ignore lifecycle and system messages.
		default:
			select {
			case c <- msg:
			case <-done:
			}
		}
	})
	pid := actorSystem.Root.Spawn(props)

	return &UntypedStream{
		c:           c,
		pid:         pid,
		actorSystem: actorSystem,
		done:        done,
	}
}
