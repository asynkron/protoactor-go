package actor

import (
	"testing"
)

// BehaviorMessage asks the test actor to replace its behavior.
type BehaviorMessage struct{}

// EchoSetBehaviorActor exercises behavior replacement through actor delivery.
type EchoSetBehaviorActor struct {
	behavior Behavior
}

// NewEchoBehaviorActor creates the behavior replacement test actor.
func NewEchoBehaviorActor() Actor {
	state := &EchoSetBehaviorActor{
		behavior: NewBehavior(),
	}
	state.behavior.Become(state.one)

	return state
}

// Receive dispatches to the actor's current behavior.
func (state *EchoSetBehaviorActor) Receive(context Context) {
	state.behavior.Receive(context)
}

func (state *EchoSetBehaviorActor) one(context Context) {
	if _, ok := context.Message().(BehaviorMessage); ok {
		state.behavior.Become(state.other)
	}
}

func (EchoSetBehaviorActor) other(context Context) {
	if _, ok := context.Message().(EchoRequest); ok {
		context.Respond(EchoResponse{})
	}
}

func TestActorCanSetBehavior(t *testing.T) {
	pid := rootContext.Spawn(PropsFromProducer(NewEchoBehaviorActor))
	defer rootContext.Stop(pid)
	rootContext.Send(pid, BehaviorMessage{})
	fut := rootContext.RequestFuture(pid, EchoRequest{}, testTimeout)
	assertFutureSuccess(fut, t)
}
