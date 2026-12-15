// Package propagator offers utilities for forwarding middleware and decorators.
package propagator

import (
	"github.com/asynkron/protoactor-go/actor"
)

// MiddlewarePropagator propagates configured middleware and context decorators to spawned child actors.
type MiddlewarePropagator struct {
	spawnMiddleware    []actor.SpawnMiddleware
	senderMiddleware   []actor.SenderMiddleware
	receiverMiddleware []actor.ReceiverMiddleware
	contextDecorators  []actor.ContextDecorator
}

// New creates a new empty MiddlewarePropagator.
func New() *MiddlewarePropagator {
	return &MiddlewarePropagator{}
}

// WithItselfForwarded configures the propagator to forward itself to child actors as spawn middleware.
func (propagator *MiddlewarePropagator) WithItselfForwarded() *MiddlewarePropagator {
	return propagator.WithSpawnMiddleware(propagator.SpawnMiddleware)
}

// WithSpawnMiddleware appends spawn middleware to be propagated to spawned children.
func (propagator *MiddlewarePropagator) WithSpawnMiddleware(middleware ...actor.SpawnMiddleware) *MiddlewarePropagator {
	propagator.spawnMiddleware = append(propagator.spawnMiddleware, middleware...)
	return propagator
}

// WithSenderMiddleware appends sender middleware to be propagated to spawned children.
func (propagator *MiddlewarePropagator) WithSenderMiddleware(middleware ...actor.SenderMiddleware) *MiddlewarePropagator {
	propagator.senderMiddleware = append(propagator.senderMiddleware, middleware...)
	return propagator
}

// WithReceiverMiddleware appends receiver middleware to be propagated to spawned children.
func (propagator *MiddlewarePropagator) WithReceiverMiddleware(middleware ...actor.ReceiverMiddleware) *MiddlewarePropagator {
	propagator.receiverMiddleware = append(propagator.receiverMiddleware, middleware...)
	return propagator
}

// WithContextDecorator appends context decorators to be propagated to spawned children.
func (propagator *MiddlewarePropagator) WithContextDecorator(decorators ...actor.ContextDecorator) *MiddlewarePropagator {
	propagator.contextDecorators = append(propagator.contextDecorators, decorators...)
	return propagator
}

// SpawnMiddleware returns an actor.SpawnMiddleware that clones the child Props and attaches
// all propagated middleware and decorators without mutating the caller's Props.
func (propagator *MiddlewarePropagator) SpawnMiddleware(next actor.SpawnFunc) actor.SpawnFunc {
	return func(actorSystem *actor.ActorSystem, id string, props *actor.Props, parentContext actor.SpawnerContext) (pid *actor.PID, e error) {
		if len(propagator.spawnMiddleware) == 0 &&
			len(propagator.senderMiddleware) == 0 &&
			len(propagator.receiverMiddleware) == 0 &&
			len(propagator.contextDecorators) == 0 {
			return next(actorSystem, id, props, parentContext)
		}
		cloned := props.Clone()
		if len(propagator.spawnMiddleware) > 0 {
			cloned.Configure(actor.WithSpawnMiddleware(propagator.spawnMiddleware...))
		}
		if len(propagator.senderMiddleware) > 0 {
			cloned.Configure(actor.WithSenderMiddleware(propagator.senderMiddleware...))
		}
		if len(propagator.receiverMiddleware) > 0 {
			cloned.Configure(actor.WithReceiverMiddleware(propagator.receiverMiddleware...))
		}
		if len(propagator.contextDecorators) > 0 {
			cloned.Configure(actor.WithContextDecorator(propagator.contextDecorators...))
		}
		return next(actorSystem, id, cloned, parentContext)
	}
}
