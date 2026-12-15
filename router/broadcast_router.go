// Package router implements message routing strategies for actor pools and groups.
package router

import (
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
	sender  actor.SenderContext
}

func (state *broadcastRouterState) SetSender(sender actor.SenderContext) {
	state.sender = sender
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
	if routees == nil || state.sender == nil {
		return
	}
	routees.ForEach(func(_ int, pid *actor.PID) {
		state.sender.Send(pid, cloneBroadcastMessage(message))
	})
}

func cloneBroadcastMessage(message interface{}) interface{} {
	env, ok := message.(*actor.MessageEnvelope)
	if !ok || env == nil {
		return message
	}
	var header map[string]string
	if env.Header != nil {
		header = env.Header.ToMap()
	}
	return &actor.MessageEnvelope{
		Header:  header,
		Message: env.Message,
		Sender:  env.Sender,
	}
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
