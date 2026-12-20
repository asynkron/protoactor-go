package router

import (
	"math/rand"
	"sync/atomic"

	"github.com/asynkron/protoactor-go/actor"
)

type randomGroupRouter struct {
	GroupRouter
}

type randomPoolRouter struct {
	PoolRouter
}

type randomRouterState struct {
	routees atomic.Pointer[actor.PIDSet]
	sender  atomic.Pointer[actor.SenderContext]
}

func (state *randomRouterState) SetSender(sender actor.SenderContext) {
	if sender == nil {
		state.sender.Store(nil)
		return
	}
	state.sender.Store(&sender)
}

func (state *randomRouterState) SetRoutees(routees *actor.PIDSet) {
	if routees == nil {
		state.routees.Store(actor.NewPIDSet())
		return
	}
	state.routees.Store(routees.Clone())
}

func (state *randomRouterState) GetRoutees() *actor.PIDSet {
	r := state.routees.Load()
	if r == nil {
		return actor.NewPIDSet()
	}
	return r.Clone()
}

func (state *randomRouterState) RouteMessage(message interface{}) {
	pid := randomRoutee(state.routees.Load())
	senderPtr := state.sender.Load()
	if pid != nil && senderPtr != nil && *senderPtr != nil {
		(*senderPtr).Send(pid, message)
	}
}

// NewRandomPool creates Props for a pool router using random routing.
func NewRandomPool(size int, opts ...actor.PropsOption) *actor.Props {
	return (&actor.Props{}).
		Configure(actor.WithSpawnFunc(spawner(&randomPoolRouter{PoolRouter{PoolSize: size}}))).
		Configure(opts...)
}

// NewRandomGroup creates Props for a group router using random routing.
func NewRandomGroup(routees ...*actor.PID) *actor.Props {
	return (&actor.Props{}).Configure(actor.WithSpawnFunc(spawner(&randomGroupRouter{GroupRouter{Routees: actor.NewPIDSet(routees...)}})))
}

func (config *randomPoolRouter) CreateRouterState() State {
	return &randomRouterState{}
}

func (config *randomGroupRouter) CreateRouterState() State {
	return &randomRouterState{}
}

func randomRoutee(routees *actor.PIDSet) *actor.PID {
	if routees == nil {
		return nil
	}
	l := routees.Len()
	if l == 0 {
		return nil
	}
	r := rand.Intn(l)
	return routees.Get(r)
}
