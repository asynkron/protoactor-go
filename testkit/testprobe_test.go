package testkit

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func TestProbeGetNextMessage(t *testing.T) {
	system := actor.NewActorSystem()
	probe := NewTestProbe()
	pid := system.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return probe }))

	system.Root.Send(pid, "hello")
	msg, err := GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "hello", msg)
}

func TestProbeFishForMessage(t *testing.T) {
	system := actor.NewActorSystem()
	probe := NewTestProbe()
	pid := system.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return probe }))

	system.Root.Send(pid, "a")
	system.Root.Send(pid, "b")
	msg, err := FishForMessage(probe, func(s string) bool { return s == "b" }, time.Second)
	require.NoError(t, err)
	require.Equal(t, "b", msg)
}

func TestProbeSender(t *testing.T) {
	system := actor.NewActorSystem()
	probe := NewTestProbe()
	probePID := system.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return probe }))

	sender := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		ctx.Request(probePID, "hi")
	}))

	msg, err := GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "hi", msg)
	require.Equal(t, sender, probe.Sender())
}

func TestProbeExpectNoMessage(t *testing.T) {
	system := actor.NewActorSystem()
	probe := NewTestProbe()
	pid := system.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return probe }))

	require.NoError(t, probe.ExpectNoMessage(50*time.Millisecond))

	system.Root.Send(pid, "hi")
	err := probe.ExpectNoMessage(50 * time.Millisecond)
	require.Error(t, err)
}

func TestProbeMailboxBarrierPreservesMessagesAndSenders(t *testing.T) {
	system := actor.NewActorSystem()
	probe := NewTestProbe()
	pid := system.Root.Spawn(probe.Props())
	sender := system.Root.Spawn(actor.PropsFromFunc(func(actor.Context) {}))
	t.Cleanup(func() {
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		require.NoError(t, system.Root.StopFuture(sender).Wait())
		system.Shutdown()
	})
	require.NoError(t, probe.ExpectMessages(0, 1, time.Second))
	process, ok := system.ProcessRegistry.Get(pid)
	require.True(t, ok)
	system.Root.RequestWithCustomSender(pid, "first", sender)
	process.SendSystemMessage(pid, &actor.Watch{Watcher: sender})
	process.SendSystemMessage(pid, &actor.Unwatch{Watcher: sender})
	system.Root.Send(pid, "second")
	require.NoError(t, probe.ExpectMessages(2, 2, time.Second))
	require.Nil(t, probe.Sender())
	// Mailbox emptiness is independent of the two unread probe messages.
	require.NoError(t, probe.ExpectEmpty(time.Second))
	message, err := GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "first", message)
	require.Equal(t, sender, probe.Sender())
	require.NoError(t, probe.ExpectMessages(0, 0, time.Second))
	require.Equal(t, sender, probe.Sender())
	message, err = GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "second", message)
	require.Nil(t, probe.Sender())
	system.Root.Send(pid, "later")
	require.NoError(t, probe.ExpectMessages(1, 0, time.Second))
	message, err = GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "later", message)
	select {
	case message := <-probe.mailbox:
		t.Fatalf("barrier leaked into probe reads: %T", message.message)
	default:
	}
}
