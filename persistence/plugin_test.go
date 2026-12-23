package persistence

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

/*
Use some common types from persistence example to setup
test cases
*/

const ActorName = "demo.actor"

var system = actor.NewActorSystem()

type dataStore struct {
	providerState ProviderState
}

// initData sets up a data store
// it adds one event to set state for every sting passed in
// set the last snapshot to given index of those events
func initData(snapshotInterval, lastSnapshot int, states ...string) *dataStore {
	// add all events
	state := NewInMemoryProvider(snapshotInterval)
	for i, s := range states {
		state.PersistEvent(ActorName, i, newMessage(s))
	}
	// mark one as a snapshot
	if lastSnapshot < len(states) {
		snapshot := states[lastSnapshot]
		state.PersistSnapshot(
			ActorName, lastSnapshot, newSnapshot(snapshot),
		)
	}
	return &dataStore{providerState: state}
}

func (p *dataStore) GetState() ProviderState {
	return p.providerState
}

type protoMsg struct {
	proto.Message
	state string
}

func (p *protoMsg) Reset()         {}
func (p *protoMsg) String() string { return p.state }
func (p *protoMsg) ProtoMessage()  {}

type (
	Message  struct{ protoMsg }
	Snapshot struct{ protoMsg }
	Query    struct{ protoMsg }
)

func newMessage(state string) *Message {
	return &Message{protoMsg: protoMsg{state: state}}
}

func newSnapshot(state string) *Snapshot {
	return &Snapshot{protoMsg: protoMsg{state: state}}
}

type myActor struct {
	Mixin
	state            string
	replay           []replayObservation
	snapshotRequests int
}

type replayObservation struct {
	message    string
	recovering bool
}

type recoveryDetails struct{}

type recoveryResult struct {
	replay           []replayObservation
	snapshotRequests int
}

var _ actor.Actor = (*myActor)(nil)

func makeActor() actor.Actor {
	return &myActor{}
}

func (a *myActor) Receive(ctx actor.Context) {
	switch msg := ctx.Message().(type) {
	case *RequestSnapshot:
		a.snapshotRequests++
		// PersistSnapshot when requested
		a.PersistSnapshot(newSnapshot(a.state))
	case *Snapshot:
		a.replay = append(a.replay, replayObservation{"snapshot:" + msg.state, a.Recovering()})
		// Restore from Snapshot
		a.state = msg.state
	case *Message:
		if a.Recovering() {
			a.replay = append(a.replay, replayObservation{"event:" + msg.state, true})
		}
		// Persist all events received outside of recovery
		if !a.Recovering() {
			a.PersistReceive(msg)
		}
		// Set state to whatever message says
		a.state = msg.state
	case *Query:
		ctx.Respond(a.state)
	case *ReplayComplete:
		a.replay = append(a.replay, replayObservation{"complete", a.Recovering()})
	case recoveryDetails:
		ctx.Respond(recoveryResult{a.replay, a.snapshotRequests})
	}
}

func TestRecoveryOrdersSnapshotEventsAndCompletion(t *testing.T) {
	store := initData(0, 1, "a", "b", "c")
	props := actor.PropsFromProducer(makeActor, actor.WithReceiverMiddleware(Using(store)))
	pid, err := system.Root.SpawnNamed(props, ActorName)
	require.NoError(t, err)
	defer func() { require.NoError(t, system.Root.PoisonFuture(pid).Wait()) }()
	result, err := system.Root.RequestFuture(pid, recoveryDetails{}, 5*time.Second).Result()
	require.NoError(t, err)
	require.Equal(t, []replayObservation{
		{"snapshot:b", true}, {"event:b", true}, {"event:c", true}, {"complete", false},
	}, result.(recoveryResult).replay)
}

func TestNonPositiveSnapshotIntervalDisablesRequests(t *testing.T) {
	for _, interval := range []int{0, -1} {
		t.Run(fmt.Sprint(interval), func(t *testing.T) {
			store := initData(interval, 0)
			props := actor.PropsFromProducer(makeActor, actor.WithReceiverMiddleware(Using(store)))
			pid, err := system.Root.SpawnNamed(props, ActorName)
			require.NoError(t, err)
			defer func() { require.NoError(t, system.Root.PoisonFuture(pid).Wait()) }()
			system.Root.Send(pid, newMessage("event"))
			result, err := system.Root.RequestFuture(pid, recoveryDetails{}, 5*time.Second).Result()
			require.NoError(t, err)
			require.Zero(t, result.(recoveryResult).snapshotRequests)
		})
	}
}

/****** test code *******/

func TestRecovery(t *testing.T) {
	cases := []struct {
		init      *dataStore
		msgs      []string
		afterMsgs string
	}{
		// replay with no state
		0: {initData(5, 0), nil, ""},

		// replay directly on snapshot, no more messages
		1: {initData(8, 2, "a", "b", "c"), nil, "c"},

		// replay with snapshot and events, add another event
		2: {initData(8, 1, "a", "b", "c"), []string{"d"}, "d"},

		// replay state and add an event, which triggers snapshot
		3: {initData(4, 1, "a", "b", "c"), []string{"d"}, "d"},

		// replay state and add an event, which triggers snapshot,
		// and then another one
		4: {initData(4, 1, "a", "b", "c"), []string{"d", "e"}, "e"},
	}

	for i, tc := range cases {
		t.Run(fmt.Sprintf("case-%d", i), func(t *testing.T) {
			rootContext := system.Root
			props := actor.PropsFromProducer(makeActor,
				actor.WithReceiverMiddleware(Using(tc.init)))
			pid, err := rootContext.SpawnNamed(props, ActorName)
			require.NoError(t, err)

			// send a bunch of messages
			for _, msg := range tc.msgs {
				rootContext.Send(pid, newMessage(msg))
			}

			// check the state after all these messages
			state, err := rootContext.RequestFuture(pid, &Query{}, 5*time.Second).Result()
			require.NoError(t, err)
			assert.Equal(t, tc.afterMsgs, state)

			// wait for shutdown
			_ = rootContext.PoisonFuture(pid).Wait()

			pid, err = rootContext.SpawnNamed(props, ActorName)
			require.NoError(t, err)

			// check the state after all these messages
			state, err = rootContext.RequestFuture(pid, &Query{}, 5*time.Second).Result()
			require.NoError(t, err)
			assert.Equal(t, tc.afterMsgs, state)

			// shutdown at end of test for cleanup
			_ = rootContext.PoisonFuture(pid).Wait()
		})
	}
}
