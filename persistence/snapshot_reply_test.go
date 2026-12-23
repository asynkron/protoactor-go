package persistence

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type snapshotReplyActor struct {
	Mixin
	snapshotHasOwnEnvelope bool
}

type snapshotReply struct {
	message                interface{}
	sender                 *actor.PID
	header                 string
	snapshotHasOwnEnvelope bool
}

func (a *snapshotReplyActor) Receive(ctx actor.Context) {
	switch message := ctx.Message().(type) {
	case *wrapperspb.StringValue:
		if !a.Recovering() {
			a.PersistReceive(message)
			ctx.Respond(snapshotReply{
				message: ctx.Message(), sender: ctx.Sender(),
				header:                 ctx.MessageHeader().Get("request-id"),
				snapshotHasOwnEnvelope: a.snapshotHasOwnEnvelope,
			})
		}
	case *RequestSnapshot:
		a.snapshotHasOwnEnvelope = ctx.Sender() == nil && ctx.MessageHeader().Get("request-id") == ""
		a.PersistSnapshot(wrapperspb.String("saved"))
	}
}

func TestPersistReceivePreservesReplyContextDuringSnapshot(t *testing.T) {
	actorSystem := actor.NewActorSystem()
	provider := NewInMemoryProvider(1)
	props := actor.PropsFromProducer(func() actor.Actor { return &snapshotReplyActor{} },
		actor.WithReceiverMiddleware(Using(&dataStore{providerState: provider})))
	pid := actorSystem.Root.Spawn(props)
	t.Cleanup(func() { require.NoError(t, actorSystem.Root.PoisonFuture(pid).Wait()) })

	message := wrapperspb.String("persist before replying")
	future := actor.NewFuture(actorSystem, 5*time.Second)
	envelope := &actor.MessageEnvelope{Message: message, Sender: future.PID()}
	envelope.SetHeader("request-id", "original")
	// RequestFuture wraps its input; send this complete envelope directly.
	actorSystem.Root.Send(pid, envelope)
	result, err := future.Result()
	require.NoError(t, err)
	reply, ok := result.(snapshotReply)
	require.True(t, ok)
	require.Same(t, message, reply.message)
	require.Equal(t, future.PID(), reply.sender)
	require.Equal(t, "original", reply.header)
	require.True(t, reply.snapshotHasOwnEnvelope)

	snapshot, index, exists := provider.GetSnapshot(pid.Id)
	require.True(t, exists)
	require.Equal(t, 0, index)
	require.Equal(t, "saved", snapshot.(*wrapperspb.StringValue).Value)
	var events []string
	provider.GetEvents(pid.Id, 0, 0, func(event interface{}) {
		events = append(events, event.(*wrapperspb.StringValue).Value)
	})
	require.Equal(t, []string{"persist before replying"}, events)
}
