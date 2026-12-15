package router

import (
	"sync"
	"sync/atomic"

	"github.com/asynkron/protoactor-go/actor"
)

// process serves as a proxy to the router implementation and forwards messages directly to the routee. This
// optimization avoids serializing router messages through an actor
type process struct {
	parent      *actor.PID
	router      atomic.Pointer[actor.PID]
	state       State
	mu          sync.Mutex
	watchers    actor.PIDSet
	stopping    int32
	actorSystem *actor.ActorSystem
}

var _ actor.Process = &process{}

func (ref *process) SendUserMessage(pid *actor.PID, message interface{}) {
	_, msg, _ := actor.UnwrapEnvelope(message)

	// Add support for PoisonPill. Originally only Stop is supported.
	if _, ok := msg.(*actor.PoisonPill); ok {
		ref.Poison(pid)
		return
	}
	if _, ok := msg.(ManagementMessage); !ok {
		if ref.state != nil {
			ref.state.RouteMessage(message)
		}
	} else if routerPID := ref.router.Load(); routerPID != nil {
		r, _ := ref.actorSystem.ProcessRegistry.Get(routerPID)
		// Always send the original message to the router actor,
		// since if the message is enveloped, the sender need to get a response.
		r.SendUserMessage(pid, message)
	}
}

func (ref *process) SendSystemMessage(pid *actor.PID, message interface{}) {
	switch msg := message.(type) {
	case *actor.Watch:
		if msg.Watcher == nil {
			return
		}
		ref.mu.Lock()
		if atomic.LoadInt32(&ref.stopping) == 1 {
			ref.mu.Unlock()
			if r, ok := ref.actorSystem.ProcessRegistry.Get(msg.Watcher); ok {
				r.SendSystemMessage(msg.Watcher, &actor.Terminated{Who: pid})
			}
			return
		}
		ref.watchers.Add(msg.Watcher)
		ref.mu.Unlock()

	case *actor.Unwatch:
		if msg.Watcher == nil {
			return
		}
		ref.mu.Lock()
		ref.watchers.Remove(msg.Watcher)
		ref.mu.Unlock()

	case *actor.Stop:
		term := &actor.Terminated{Who: pid}
		ref.mu.Lock()
		watchers := make([]*actor.PID, 0, ref.watchers.Len())
		ref.watchers.ForEach(func(_ int, other *actor.PID) {
			if !other.Equal(ref.parent) {
				watchers = append(watchers, other)
			}
		})
		parent := ref.parent
		ref.mu.Unlock()

		for _, other := range watchers {
			if r, ok := ref.actorSystem.ProcessRegistry.Get(other); ok {
				r.SendSystemMessage(other, term)
			}
		}
		// Notify parent
		if parent != nil {
			if r, ok := ref.actorSystem.ProcessRegistry.Get(parent); ok {
				r.SendSystemMessage(parent, term)
			}
		}

	default:
		if routerPID := ref.router.Load(); routerPID != nil {
			r, _ := ref.actorSystem.ProcessRegistry.Get(routerPID)
			r.SendSystemMessage(pid, message)
		}
	}
}

func (ref *process) Stop(pid *actor.PID) {
	if atomic.SwapInt32(&ref.stopping, 1) == 1 {
		return
	}

	if routerPID := ref.router.Load(); routerPID != nil {
		_ = ref.actorSystem.Root.StopFuture(routerPID).Wait()
	}
	ref.actorSystem.ProcessRegistry.Remove(pid)
	ref.SendSystemMessage(pid, &actor.Stop{})
}

func (ref *process) Poison(pid *actor.PID) {
	if atomic.SwapInt32(&ref.stopping, 1) == 1 {
		return
	}

	if routerPID := ref.router.Load(); routerPID != nil {
		_ = ref.actorSystem.Root.PoisonFuture(routerPID).Wait()
	}
	ref.actorSystem.ProcessRegistry.Remove(pid)
	ref.SendSystemMessage(pid, &actor.Stop{})
}
