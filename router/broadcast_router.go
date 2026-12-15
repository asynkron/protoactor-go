// Package router implements message routing strategies for actor pools and groups.
package router

import (
	"maps"
	"sync/atomic"

	"github.com/asynkron/protoactor-go/actor"
)

type broadcastGroupRouter struct {
	GroupRouter
}

type broadcastPoolRouter struct {
	PoolRouter
}

type broadcastRouterState struct {
	routees atomic.Pointer[actor.PIDSet]
	sender  atomic.Pointer[actor.SenderContext]
}

func (state *broadcastRouterState) SetSender(sender actor.SenderContext) {
	if sender == nil {
		state.sender.Store(nil)
		return
	}
	state.sender.Store(&sender)
}

func (state *broadcastRouterState) SetRoutees(routees *actor.PIDSet) {
	if routees == nil {
		state.routees.Store(actor.NewPIDSet())
		return
	}
	state.routees.Store(routees.Clone())
}

func (state *broadcastRouterState) GetRoutees() *actor.PIDSet {
	r := state.routees.Load()
	if r == nil {
		return actor.NewPIDSet()
	}
	return r.Clone()
}

func (state *broadcastRouterState) RouteMessage(message interface{}) {
	routees := state.routees.Load()
	senderPtr := state.sender.Load()
	if routees == nil || senderPtr == nil || *senderPtr == nil {
		return
	}
	sender := *senderPtr
	if routees.Len() == 1 {
		if pid := routees.Get(0); pid != nil {
			sender.Send(pid, message)
		}
		return
	}
	routees.ForEach(func(_ int, pid *actor.PID) {
		sender.Send(pid, cloneBroadcastMessage(message))
	})
}

func cloneBroadcastMessage(message interface{}) interface{} {
	env, ok := message.(*actor.MessageEnvelope)
	if !ok || env == nil {
		return message
	}
	cp := &actor.MessageEnvelope{
		Message: env.Message,
		Sender:  env.Sender,
	}
	if len(env.Header) > 0 {
		cp.Header = maps.Clone(env.Header)
	}
	return cp
}

// NewBroadcastPool creates Props for a pool router that broadcasts messages to all routees.
func NewBroadcastPool(size int, opts ...actor.PropsOption) *actor.Props {
	return (&actor.Props{}).
		Configure(actor.WithSpawnFunc(spawner(&broadcastPoolRouter{PoolRouter{PoolSize: size}}))).
		Configure(opts...)
}

// NewBroadcastGroup creates Props for a group router that broadcasts messages to all routees.
func NewBroadcastGroup(routees ...*actor.PID) *actor.Props {
	return (&actor.Props{}).Configure(actor.WithSpawnFunc(spawner(&broadcastGroupRouter{GroupRouter{Routees: actor.NewPIDSet(routees...)}})))
}

func (config *broadcastPoolRouter) CreateRouterState() State {
	return &broadcastRouterState{}
}

func (config *broadcastGroupRouter) CreateRouterState() State {
	return &broadcastRouterState{}
}
