package testkit

import (
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func TestMailboxStatsCapturesMessages(t *testing.T) {
	system := actor.NewActorSystem()
	turn := newHeldTurn(t)
	stats := NewTestMailboxStats(func(message interface{}) bool { return message == turn })
	props := actor.PropsFromFunc(func(ctx actor.Context) {
		if ctx.Message() == turn {
			close(turn.entered)
			<-turn.release
		}
	}, WithMailboxStats(stats))
	pid := system.Root.Spawn(props)
	t.Cleanup(func() {
		turn.unblock()
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		system.Shutdown()
	})

	system.Root.Send(pid, turn)
	awaitValue(t, turn.entered)
	select {
	case <-stats.Reset:
		t.Fatal("receive predicate signaled before invocation completed")
	default:
	}
	require.Len(t, stats.Snapshot().Received, 1) // Only Started has completed.
	turn.unblock()
	awaitValue(t, stats.Reset)

	events := stats.Snapshot()
	require.Len(t, events.Posted, 2)
	require.Same(t, turn, events.Posted[1])
	require.Len(t, events.Received, 2)
	require.Same(t, turn, events.Received[1])
}

func TestMailboxStatsResetCoalescesWithoutBlockingProcessing(t *testing.T) {
	system := actor.NewActorSystem()
	stats := NewTestMailboxStats(func(message interface{}) bool { return message == "match" })
	pid := system.Root.Spawn(actor.PropsFromFunc(func(actor.Context) {}, WithMailboxStats(stats),
		actor.WithDispatcher(actor.NewSynchronizedDispatcher(300))))
	t.Cleanup(func() {
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		system.Shutdown()
	})

	// The synchronous dispatcher finishes each receive callback before Send
	// returns. A full notification channel must not block the second match.
	system.Root.Send(pid, "match")
	system.Root.Send(pid, "match")
	awaitValue(t, stats.Reset)
	select {
	case <-stats.Reset:
		t.Fatal("matching receives did not coalesce")
	default:
	}
	system.Root.Send(pid, "match")
	awaitValue(t, stats.Reset)
	require.NoError(t, stats.ExpectMessages(3, 1, time.Second))
}

func TestMailboxStatsConcurrent(t *testing.T) {
	stats := NewTestMailboxStats(nil)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func(v int) {
			defer wg.Done()
			stats.MessagePosted(v)
		}(i)
		go func(v int) {
			defer wg.Done()
			stats.MessageReceived(v)
		}(i)
	}
	wg.Wait()
	require.Len(t, stats.Posted, 100)
	require.Len(t, stats.Received, 100)
}
