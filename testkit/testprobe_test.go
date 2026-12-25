package testkit

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func newMessageProbe(t *testing.T) (*actor.ActorSystem, *TestProbe, *actor.PID) {
	t.Helper()
	system := actor.NewActorSystem()
	probe := NewTestProbe()
	pid := system.Root.Spawn(actor.PropsFromProducer(func() actor.Actor { return probe }))
	t.Cleanup(func() {
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		system.Shutdown()
	})
	return system, probe, pid
}

func TestProbeSubsequentStartedMessages(t *testing.T) {
	system, probe, pid := newMessageProbe(t)
	sender := actor.NewPID("test", "sender")
	// An ordinary message establishes that initial startup was hidden.
	system.Root.Send(pid, "ready")
	message, err := GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "ready", message)

	for i := 0; i < 2; i++ {
		started := &actor.Started{}
		system.Root.RequestWithCustomSender(pid, started, sender)
		got, err := GetNextMessageOf[*actor.Started](probe, time.Second)
		require.NoError(t, err)
		require.Same(t, started, got)
		require.Equal(t, sender, probe.Sender())
		require.Equal(t, pid, probe.Context().Self())
	}
}

func TestProbeFishForMessage(t *testing.T) {
	system, probe, pid := newMessageProbe(t)
	sender := actor.NewPID("test", "matching-sender")

	system.Root.RequestWithCustomSender(pid, 42, actor.NewPID("test", "wrong-type"))
	system.Root.Send(pid, "a")
	system.Root.RequestWithCustomSender(pid, "b", sender)
	system.Root.Send(pid, "after")
	message, err := FishForMessage(probe, func(message string) bool { return message == "b" }, time.Second)
	require.NoError(t, err)
	require.Equal(t, "b", message)
	require.Equal(t, sender, probe.Sender())
	message, err = GetNextMessageOf[string](probe, time.Second)
	require.NoError(t, err)
	require.Equal(t, "after", message)
	require.Nil(t, probe.Sender())
}

func TestProbeNextMessageMatching(t *testing.T) {
	for _, test := range []struct {
		name    string
		message interface{}
		wantErr string
	}{
		{name: "matching content", message: "hello"},
		{name: "wrong type", message: 42, wantErr: "expected type string, actual type int"},
		{name: "predicate rejected", message: "other", wantErr: "condition not met"},
	} {
		t.Run(test.name, func(t *testing.T) {
			system, probe, pid := newMessageProbe(t)
			sender := actor.NewPID("test", "sender")
			system.Root.RequestWithCustomSender(pid, test.message, sender)
			system.Root.Send(pid, "hello")
			message, err := GetNextMessageWhere(probe, func(message string) bool { return message == "hello" }, time.Second)
			if test.wantErr == "" {
				require.NoError(t, err)
				require.Equal(t, "hello", message)
			} else {
				require.ErrorContains(t, err, test.wantErr)
			}
			require.Equal(t, sender, probe.Sender())
			// Next-message checks consume only one entry, including on mismatch.
			message, err = GetNextMessageOf[string](probe, time.Second)
			require.NoError(t, err)
			require.Equal(t, "hello", message)
			require.Nil(t, probe.Sender())
		})
	}
}

func TestProbeExpectNoMessage(t *testing.T) {
	system, probe, pid := newMessageProbe(t)

	require.NoError(t, probe.ExpectNoMessage(50*time.Millisecond))

	system.Root.Send(pid, "hi")
	err := probe.ExpectNoMessage(50 * time.Millisecond)
	require.ErrorContains(t, err, "received message of type string")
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
