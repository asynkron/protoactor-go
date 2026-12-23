// Package stream bridges actors with Go channels.
package stream

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

// TypedStream converts application actor messages of type T into an unbuffered channel.
type TypedStream[T any] struct {
	c           chan T
	pid         *actor.PID
	actorSystem *actor.ActorSystem
	done        chan struct{}
	closeOnce   sync.Once
}

// C returns the underlying receive-only channel for messages of type T.
func (s *TypedStream[T]) C() <-chan T {
	return s.c
}

// PID returns the PID of the backing actor.
func (s *TypedStream[T]) PID() *actor.PID {
	return s.pid
}

// Close releases blocked delivery, waits for the backing actor to terminate, and
// closes the output. Pending messages may be discarded, and concurrent receives
// may complete during shutdown. Repeated and concurrent calls are safe; after
// Close returns, the output is closed. Do not call Close from the backing actor's
// receiver middleware, since it waits for that actor.
func (s *TypedStream[T]) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		stopStream(s.actorSystem, s.pid)
		close(s.c)
	})
}

// NewTypedStream spawns an actor that forwards messages of type T to an unbuffered
// channel, excluding actor lifecycle and system messages. Close the stream when
// finished. The actor mailbox can accumulate messages while delivery is blocked.
func NewTypedStream[T any](actorSystem *actor.ActorSystem) *TypedStream[T] {
	c := make(chan T)
	done := make(chan struct{})

	props := actor.PropsFromFunc(func(ctx actor.Context) {
		switch msg := ctx.Message().(type) {
		case actor.AutoReceiveMessage, actor.SystemMessage:
			// Ignore lifecycle and system messages.
		case T:
			select {
			case c <- msg:
			case <-done:
			}
		}
	})
	pid := actorSystem.Root.Spawn(props)

	return &TypedStream[T]{
		c:           c,
		pid:         pid,
		actorSystem: actorSystem,
		done:        done,
	}
}
