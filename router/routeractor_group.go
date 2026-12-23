package router

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

type groupRouterActor struct {
	props     *actor.Props
	config    RouterConfig
	state     State
	wg        *sync.WaitGroup
	startOnce sync.Once
}

// Receive handles group membership without taking ownership of external routees.
func (a *groupRouterActor) Receive(context actor.Context) {
	switch m := context.Message().(type) {
	case *actor.Started:
		a.config.OnStarted(context, a.props, a.state)
		a.startOnce.Do(a.wg.Done)

	case *AddRoutee:
		if m.PID == nil {
			return
		}
		r := a.state.GetRoutees()
		if r.Contains(m.PID) {
			return
		}
		context.Watch(m.PID)
		r.Add(m.PID)
		a.state.SetRoutees(r)

	case *RemoveRoutee:
		if m.PID == nil {
			return
		}
		r := a.state.GetRoutees()
		if !r.Contains(m.PID) {
			return
		}

		context.Unwatch(m.PID)
		r.Remove(m.PID)
		a.state.SetRoutees(r)

	case *BroadcastMessage:
		msg := m.Message
		sender := context.Sender()
		a.state.GetRoutees().ForEach(func(_ int, pid *actor.PID) {
			context.RequestWithCustomSender(pid, msg, sender)
		})

	case *GetRoutees:
		r := a.state.GetRoutees()
		routees := make([]*actor.PID, r.Len())
		r.ForEach(func(i int, pid *actor.PID) {
			routees[i] = pid
		})

		context.Respond(&Routees{PIDs: routees})

	case *actor.Terminated:
		routees := a.state.GetRoutees()
		if routees.Remove(m.Who) {
			a.state.SetRoutees(routees)
		}
	}
}
