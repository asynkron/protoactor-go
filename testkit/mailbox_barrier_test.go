package testkit

import (
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

type heldTurn struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func newHeldTurn(t *testing.T) *heldTurn {
	t.Helper()
	turn := &heldTurn{entered: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(turn.unblock)
	return turn
}

func (turn *heldTurn) unblock() { turn.once.Do(func() { close(turn.release) }) }

func awaitValue[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for test handshake")
		var zero T
		return zero
	}
}

type barrierResult struct {
	snapshot MailboxSnapshot
	err      error
}

// Signals after actual placement, so tests can enqueue later entries on the
// correct side of the marker without timing assumptions or polling.
type barrierNotificationMailbox struct {
	actor.Mailbox
	posted chan struct{}
}

func (m *barrierNotificationMailbox) PostUserMessage(message interface{}) {
	m.Mailbox.PostUserMessage(message)
	if _, ok := message.(*mailboxBarrier); ok {
		m.posted <- struct{}{}
	}
}

func observeBarrierPlacement(stats *TestMailboxStats) <-chan struct{} {
	posted := make(chan struct{}, 10)
	stats.mu.Lock()
	stats.mailbox = &barrierNotificationMailbox{Mailbox: stats.mailbox, posted: posted}
	stats.mu.Unlock()
	return posted
}

func startBarrier(stats *TestMailboxStats, timeout time.Duration) <-chan barrierResult {
	result := make(chan barrierResult, 1)
	go func() {
		snapshot, err := stats.Barrier(timeout)
		result <- barrierResult{snapshot: snapshot, err: err}
	}()
	return result
}

func spawnObservedActor(t *testing.T) (*actor.ActorSystem, *actor.PID, *TestMailboxStats, <-chan interface{}) {
	t.Helper()
	system := actor.NewActorSystem()
	stats := NewTestMailboxStats(nil)
	received := make(chan interface{}, 1000)
	pid := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		switch message := ctx.Message().(type) {
		case *actor.Started, *actor.Stopping, *actor.Stopped:
		case *heldTurn:
			close(message.entered)
			<-message.release
		default:
			received <- message
		}
	}, WithMailboxStats(stats)))
	t.Cleanup(func() {
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		system.Shutdown()
	})
	require.NoError(t, stats.ExpectMessages(0, 1, time.Second))
	return system, pid, stats, received
}

func TestMailboxBarrierWaitsForUserAndSystemProcessing(t *testing.T) {
	system, pid, stats, received := spawnObservedActor(t)
	turn := newHeldTurn(t)
	system.Root.Send(pid, turn)
	awaitValue(t, turn.entered)
	system.Root.Send(pid, "first")
	system.Root.Send(pid, "second")
	process, ok := system.ProcessRegistry.Get(pid)
	require.True(t, ok)
	process.SendSystemMessage(pid, &actor.SuspendMailbox{})
	process.SendSystemMessage(pid, &actor.Watch{Watcher: pid})
	process.SendSystemMessage(pid, &actor.ResumeMailbox{})
	process.SendSystemMessage(pid, &actor.Unwatch{Watcher: pid})

	posted := observeBarrierPlacement(stats)
	result := startBarrier(stats, time.Second)
	awaitValue(t, posted)
	select {
	case <-result:
		t.Fatal("barrier completed while the earlier turn was held")
	default:
	}
	events := stats.Snapshot()
	require.Len(t, events.Posted, 8) // Started, held turn, two users, four systems.
	require.Len(t, events.Received, 1)
	turn.unblock()
	observation := awaitValue(t, result)
	require.NoError(t, observation.err)
	require.NoError(t, observation.snapshot.ExpectUserMessages(3))
	require.NoError(t, observation.snapshot.ExpectSystemMessages(4))
	require.NoError(t, observation.snapshot.ExpectEmpty())
	require.Equal(t, "first", awaitValue(t, received))
	require.Equal(t, "second", awaitValue(t, received))
	events = stats.Snapshot()
	require.Len(t, events.Posted, 8)
	require.Len(t, events.Received, 8)
	// System priority remains intact despite earlier user posts.
	require.IsType(t, &actor.SuspendMailbox{}, events.Received[2])
	require.IsType(t, &actor.Watch{}, events.Received[3])
	require.IsType(t, &actor.ResumeMailbox{}, events.Received[4])
	require.IsType(t, &actor.Unwatch{}, events.Received[5])
	require.Equal(t, "first", events.Received[6])
	require.Equal(t, "second", events.Received[7])
	require.NoError(t, stats.ExpectEmpty(time.Second))
	require.NoError(t, stats.ExpectMessages(0, 0, time.Second))
}

func TestMailboxBarrierDefinesIntervalAndEmpty(t *testing.T) {
	system, pid, stats, _ := spawnObservedActor(t)
	first := newHeldTurn(t)
	later := newHeldTurn(t)
	system.Root.Send(pid, first)
	awaitValue(t, first.entered)
	posted := observeBarrierPlacement(stats)
	result := startBarrier(stats, time.Second)
	awaitValue(t, posted)
	system.Root.Send(pid, later)
	process, ok := system.ProcessRegistry.Get(pid)
	require.True(t, ok)
	// This system post is later than the marker, but system priority lets it
	// overtake the marker and therefore join the first interval.
	process.SendSystemMessage(pid, &actor.Unwatch{Watcher: pid})
	first.unblock()
	observation := awaitValue(t, result)
	require.NoError(t, observation.err)
	require.NoError(t, observation.snapshot.ExpectUserMessages(1))
	require.NoError(t, observation.snapshot.ExpectSystemMessages(1))
	require.EqualError(t, observation.snapshot.ExpectEmpty(), "pending messages: expected 0, actual 1")
	awaitValue(t, later.entered)
	later.unblock()
	// A successful barrier fixes the interval even if the empty assertion fails.
	require.NoError(t, stats.ExpectMessages(1, 0, time.Second))
	require.NoError(t, stats.ExpectEmpty(time.Second))
}

func TestMailboxBarrierTimeoutAndFailedAssertion(t *testing.T) {
	system, pid, stats, received := spawnObservedActor(t)
	turn := newHeldTurn(t)
	system.Root.Send(pid, turn)
	awaitValue(t, turn.entered)
	posted := observeBarrierPlacement(stats)
	const timeout = 100 * time.Millisecond
	failure := make(chan error, 1)
	go func() { failure <- stats.ExpectMessages(1, 0, timeout) }()
	awaitValue(t, posted)
	err := awaitValue(t, failure)
	require.ErrorContains(t, err, "expected user 1, system 0")
	require.ErrorContains(t, err, "timed out after 100ms")
	require.ErrorContains(t, err, "actual user 0, system 0, pending 1")

	turn.unblock()
	// The timed-out marker must not consume the held turn when it eventually runs.
	err = stats.ExpectMessages(2, 1, time.Second)
	require.EqualError(t, err, "mailbox messages: expected user 2, system 1; actual user 1, system 0")
	system.Root.Send(pid, "next interval")
	require.NoError(t, stats.ExpectMessages(1, 0, time.Second))
	require.Equal(t, "next interval", awaitValue(t, received))
	require.NoError(t, stats.ExpectEmpty(time.Second))
}

func TestMailboxBarrierSuspensionAndZeroTimeout(t *testing.T) {
	system, pid, stats, received := spawnObservedActor(t)
	process, ok := system.ProcessRegistry.Get(pid)
	require.True(t, ok)
	process.SendSystemMessage(pid, &actor.SuspendMailbox{})
	t.Cleanup(func() { process.SendSystemMessage(pid, &actor.ResumeMailbox{}) })
	system.Root.Send(pid, "suspended")
	_, err := stats.Barrier(20 * time.Millisecond)
	require.ErrorContains(t, err, "timed out")
	process.SendSystemMessage(pid, &actor.ResumeMailbox{})
	// Zero means the default bound. A negative duration expires immediately.
	require.NoError(t, stats.ExpectMessages(1, 2, 0))
	require.Equal(t, "suspended", awaitValue(t, received))
	_, err = stats.Barrier(-time.Second)
	require.ErrorContains(t, err, "timed out")
	require.NoError(t, stats.ExpectMessages(0, 0, time.Second))
}

func TestMailboxBarrierConcurrentSnapshotsAndQueueCategories(t *testing.T) {
	system, pid, stats, received := spawnObservedActor(t)
	stop := make(chan struct{})
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		for {
			select {
			case <-stop:
				return
			default:
				_ = stats.Snapshot()
			}
		}
	}()
	t.Cleanup(func() { close(stop); awaitValue(t, joined) })
	process, ok := system.ProcessRegistry.Get(pid)
	require.True(t, ok)
	for i := 0; i < 100; i++ {
		// A system-typed payload posted through the user queue is a user entry.
		system.Root.Send(pid, &actor.Unwatch{Watcher: pid})
		process.SendSystemMessage(pid, &actor.Unwatch{Watcher: pid})
	}
	require.NoError(t, stats.ExpectMessages(100, 100, time.Second))
	for i := 0; i < 100; i++ {
		require.IsType(t, &actor.Unwatch{}, awaitValue(t, received))
	}
	events := stats.Snapshot()
	events.Posted[0] = "mutated snapshot"
	require.IsType(t, &actor.Started{}, stats.Snapshot().Posted[0])
}

func TestMailboxSnapshotCountFailures(t *testing.T) {
	snapshot := MailboxSnapshot{Processed: MailboxCounts{User: 3, System: 2}}
	require.EqualError(t, snapshot.ExpectUserMessages(4), "user messages: expected 4, actual 3")
	require.EqualError(t, snapshot.ExpectSystemMessages(1), "system messages: expected 1, actual 2")
}

func TestMailboxBarrierRequiresAttachment(t *testing.T) {
	_, err := NewTestMailboxStats(nil).Barrier(time.Second)
	require.ErrorContains(t, err, "requires WithMailboxStats")
	_, err = NewTestProbe().Barrier(time.Second)
	require.ErrorContains(t, err, "requires WithMailboxStats")
}

func TestMailboxBarrierCountsIndependentlyOfReceiveAndSendStats(t *testing.T) {
	system := actor.NewActorSystem()
	stats := NewTestMailboxStats(nil)
	pid := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if message, ok := ctx.Message().(string); ok {
			ctx.Respond(message)
		}
	}, WithMailboxStats(stats), WithReceiveStats(stats), WithSendStats(stats)))
	t.Cleanup(func() {
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		system.Shutdown()
	})
	require.NoError(t, stats.ExpectMessages(0, 1, time.Second))
	response, err := system.Root.RequestFuture(pid, "echo", time.Second).Result()
	require.NoError(t, err)
	require.Equal(t, "echo", response)
	require.NoError(t, stats.ExpectMessages(1, 0, time.Second))
	require.NoError(t, stats.ExpectEmpty(time.Second))
}

func TestMailboxBarrierSerializesWithinTimeoutBudget(t *testing.T) {
	system, pid, stats, _ := spawnObservedActor(t)
	turn := newHeldTurn(t)
	system.Root.Send(pid, turn)
	awaitValue(t, turn.entered)
	posted := observeBarrierPlacement(stats)
	first := startBarrier(stats, time.Second)
	awaitValue(t, posted)
	_, err := stats.Barrier(20 * time.Millisecond)
	require.ErrorContains(t, err, "timed out after 20ms")
	turn.unblock()
	observation := awaitValue(t, first)
	require.NoError(t, observation.err)
	require.NoError(t, observation.snapshot.ExpectUserMessages(1))
	require.NoError(t, stats.ExpectMessages(0, 0, time.Second))
}

func TestMailboxBarrierConcurrentCallersConsumeIntervalOnce(t *testing.T) {
	system, pid, stats, _ := spawnObservedActor(t)
	turn := newHeldTurn(t)
	system.Root.Send(pid, turn)
	awaitValue(t, turn.entered)
	posted := observeBarrierPlacement(stats)

	const callers = 8
	start := make(chan struct{})
	results := make(chan barrierResult, callers)
	var ready sync.WaitGroup
	ready.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			ready.Done()
			<-start
			snapshot, err := stats.Barrier(3 * time.Second)
			results <- barrierResult{snapshot: snapshot, err: err}
		}()
	}
	ready.Wait()
	close(start)
	awaitValue(t, posted)
	select {
	case <-results:
		t.Fatal("a concurrent barrier completed while the earlier turn was held")
	default:
	}
	turn.unblock()

	// Caller order is deliberately unspecified. Exactly one interval owns the
	// held turn; every other successful caller observes an empty interval.
	intervalsWithTurn := 0
	for i := 0; i < callers; i++ {
		result := awaitValue(t, results)
		require.NoError(t, result.err)
		require.NoError(t, result.snapshot.ExpectSystemMessages(0))
		require.NoError(t, result.snapshot.ExpectEmpty())
		switch result.snapshot.Processed.User {
		case 0:
		case 1:
			intervalsWithTurn++
		default:
			t.Fatalf("unexpected interval: %+v", result.snapshot)
		}
	}
	require.Equal(t, 1, intervalsWithTurn)
	require.NoError(t, stats.ExpectMessages(0, 0, time.Second))
}

func TestMailboxBarrierWithSynchronousDispatcher(t *testing.T) {
	system := actor.NewActorSystem()
	stats := NewTestMailboxStats(nil)
	turn := newHeldTurn(t)
	pid := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(string); ok {
			close(turn.entered)
			<-turn.release
		}
	}, WithMailboxStats(stats), actor.WithDispatcher(actor.NewSynchronizedDispatcher(300))))
	posted := make(chan struct{})
	go func() {
		system.Root.Send(pid, "held")
		close(posted)
	}()
	// Unblock and join the synchronous send before attempting synchronous stop.
	t.Cleanup(func() {
		turn.unblock()
		awaitValue(t, posted)
		require.NoError(t, system.Root.StopFuture(pid).Wait())
		system.Shutdown()
	})
	awaitValue(t, turn.entered)
	_, err := stats.Barrier(20 * time.Millisecond)
	require.ErrorContains(t, err, "timed out")
	turn.unblock()
	awaitValue(t, posted)
	require.NoError(t, stats.ExpectMessages(1, 1, time.Second))
}
