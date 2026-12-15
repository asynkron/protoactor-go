package router

import (
	"sync/atomic"

	"github.com/asynkron/protoactor-go/actor"
)

type roundRobinGroupRouter struct {
	GroupRouter
}

type roundRobinPoolRouter struct {
	PoolRouter
}

type roundRobinState struct {
	index   atomic.Uint64
	routees atomic.Pointer[actor.PIDSet]
	sender  atomic.Pointer[actor.SenderContext]
}

func (state *roundRobinState) SetSender(sender actor.SenderContext) {
	if sender == nil {
		state.sender.Store(nil)
		return
	}
	state.sender.Store(&sender)
}

func (state *roundRobinState) SetRoutees(routees *actor.PIDSet) {
	if routees == nil {
		state.routees.Store(actor.NewPIDSet())
		return
	}
	state.routees.Store(routees.Clone())
}

func (state *roundRobinState) GetRoutees() *actor.PIDSet {
	r := state.routees.Load()
	if r == nil {
		return actor.NewPIDSet()
	}
	return r.Clone()
}

func (state *roundRobinState) RouteMessage(message interface{}) {
	pid := roundRobinRoutee(&state.index, state.routees.Load())
	senderPtr := state.sender.Load()
	if pid != nil && senderPtr != nil && *senderPtr != nil {
		(*senderPtr).Send(pid, message)
	}
}

// NewRoundRobinPool creates Props for a pool router using round-robin routing.
func NewRoundRobinPool(size int, opts ...actor.PropsOption) *actor.Props {
	return (&actor.Props{}).
		Configure(actor.WithSpawnFunc(spawner(&roundRobinPoolRouter{PoolRouter{PoolSize: size}}))).
		Configure(opts...)
}

// NewRoundRobinGroup creates Props for a group router using round-robin routing.
func NewRoundRobinGroup(routees ...*actor.PID) *actor.Props {
	return (&actor.Props{}).Configure(actor.WithSpawnFunc(spawner(&roundRobinGroupRouter{GroupRouter{Routees: actor.NewPIDSet(routees...)}})))
}

func (config *roundRobinPoolRouter) CreateRouterState() State {
	return &roundRobinState{}
}

func (config *roundRobinGroupRouter) CreateRouterState() State {
	return &roundRobinState{}
}

func roundRobinRoutee(index *atomic.Uint64, routees *actor.PIDSet) *actor.PID {
	if routees == nil {
		return nil
	}
	mod := routees.Len()
	if mod == 0 {
		return nil
	}
	i := index.Add(1)
	return routees.Get(int(i % uint64(mod)))
}
