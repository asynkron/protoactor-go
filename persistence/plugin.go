package persistence

import (
	"github.com/asynkron/protoactor-go/actor"
	"google.golang.org/protobuf/proto"
)

type persistent interface {
	init(provider Provider, context actor.Context)
	PersistReceive(message proto.Message)
	PersistSnapshot(snapshot proto.Message)
	Recovering() bool
	Name() string
}

// Mixin adds event persistence and snapshot recovery to an actor.
type Mixin struct {
	eventIndex    int
	providerState ProviderState
	name          string
	receiver      receiver
	recovering    bool
}

// enforces that Mixin implements persistent interface
// (if they diverge, code breaks in other packages)
var _ persistent = (*Mixin)(nil)

// Recovering reports whether snapshot and event replay is in progress.
func (mixin *Mixin) Recovering() bool {
	return mixin.recovering
}

// Name returns the actor's persistence identity.
func (mixin *Mixin) Name() string {
	return mixin.name
}

// PersistReceive stores an event and requests a snapshot at a positive interval.
func (mixin *Mixin) PersistReceive(message proto.Message) {
	mixin.providerState.PersistEvent(mixin.Name(), mixin.eventIndex, message)
	if interval := mixin.providerState.GetSnapshotInterval(); interval > 0 && mixin.eventIndex%interval == 0 {
		// Snapshot delivery is synchronous and replaces the current envelope.
		// Restore it before the caller resumes, including when the callback panics.
		current := mixin.receiver.Capture()
		defer current.Apply()
		mixin.receiver.Receive(&actor.MessageEnvelope{Message: &RequestSnapshot{}})
	}
	mixin.eventIndex++
}

// PersistSnapshot stores a snapshot at the current recovery index.
func (mixin *Mixin) PersistSnapshot(snapshot proto.Message) {
	mixin.providerState.PersistSnapshot(mixin.Name(), mixin.eventIndex, snapshot)
}

func (mixin *Mixin) init(provider Provider, context actor.Context) {
	if mixin.providerState == nil {
		mixin.providerState = provider.GetState()
	}

	receiver := context.(receiver)

	mixin.name = context.Self().Id
	mixin.eventIndex = 0
	mixin.receiver = receiver
	mixin.recovering = true

	mixin.providerState.Restart()
	if snapshot, eventIndex, ok := mixin.providerState.GetSnapshot(mixin.Name()); ok {
		mixin.eventIndex = eventIndex
		receiver.Receive(&actor.MessageEnvelope{Message: snapshot})
	}
	mixin.providerState.GetEvents(mixin.Name(), mixin.eventIndex, 0 /* 0 means max */, func(e interface{}) {
		receiver.Receive(&actor.MessageEnvelope{Message: e})
		mixin.eventIndex++
	})
	mixin.recovering = false
	receiver.Receive(&actor.MessageEnvelope{Message: &ReplayComplete{}})
}

type receiver interface {
	Capture() *actor.CapturedContext
	Receive(message *actor.MessageEnvelope)
}
