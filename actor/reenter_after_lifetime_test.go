package actor_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/scheduler"
	"github.com/asynkron/protoactor-go/testkit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const reentryDeadline = 5 * time.Second

type reentryRequest struct {
	future actor.Future
}

type reentryCallback struct {
	owner     int
	current   int
	message   interface{}
	sender    *actor.PID
	header    string
	result    interface{}
	err       error
	inReceive bool
}

type reentryGate struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func newReentryGate(t *testing.T) *reentryGate {
	t.Helper()
	gate := &reentryGate{entered: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(gate.unblock)
	return gate
}

func (g *reentryGate) unblock() { g.once.Do(func() { close(g.release) }) }

type reentryChild struct {
	stopping *reentryGate
}

type reentryActor struct {
	instance  int
	fixture   *reentryFixture
	inReceive bool
}

// Receive drives the registration, lifecycle and occupied-mailbox handshakes.
func (a *reentryActor) Receive(ctx actor.Context) {
	a.inReceive = true
	defer func() { a.inReceive = false }()
	switch message := ctx.Message().(type) {
	case *actor.Started:
		a.fixture.started <- a.instance
	case *reentryRequest:
		ctx.ReenterAfter(message.future, func(result interface{}, err error) {
			a.fixture.callbacks <- reentryCallback{
				owner: a.instance, current: ctx.Actor().(*reentryActor).instance,
				message: ctx.Message(), sender: ctx.Sender(),
				header: ctx.MessageHeader().Get("request-id"),
				result: result, err: err, inReceive: a.inReceive,
			}
			ctx.Respond(result)
		})
		a.fixture.registered <- a.instance
	case *reentryGate:
		close(message.entered)
		<-message.release
	case *reentryChild:
		ctx.Spawn(actor.PropsFromFunc(func(childCtx actor.Context) {
			if _, ok := childCtx.Message().(*actor.Stopping); ok {
				close(message.stopping.entered)
				<-message.stopping.release
			}
		}))
	}
}

type reentryFixture struct {
	system        *actor.ActorSystem
	pid           *actor.PID
	process       actor.Process
	producer      actor.Producer
	propsOptions  []actor.PropsOption
	stats         *testkit.TestMailboxStats
	clock         *scheduler.ManualClock
	timers        *scheduler.TimerScheduler
	registrations chan scheduler.TimerRegistration
	started       chan int
	registered    chan int
	callbacks     chan reentryCallback
}

func newReentryFixture(t *testing.T, options ...actor.PropsOption) *reentryFixture {
	t.Helper()
	f := &reentryFixture{
		system:        actor.NewActorSystem(),
		clock:         scheduler.NewManualClock(time.Time{}),
		registrations: make(chan scheduler.TimerRegistration, 1),
		started:       make(chan int, 8), registered: make(chan int, 8),
		callbacks:    make(chan reentryCallback, 8),
		propsOptions: options,
	}
	f.timers = scheduler.NewTimerScheduler(f.system.Root,
		scheduler.WithClock(f.clock),
		scheduler.WithRegistrationHook(func(registration scheduler.TimerRegistration) {
			f.registrations <- registration
		}))
	instance := 0
	f.producer = func() actor.Actor {
		instance++
		return &reentryActor{instance: instance, fixture: f}
	}
	f.spawn(t)
	t.Cleanup(func() {
		assert.NoError(t, f.system.Root.StopFuture(f.pid).Wait())
		f.system.Shutdown()
	})
	require.Equal(t, 1, awaitReentry(t, f.started))
	f.barrier(t)
	return f
}

func (f *reentryFixture) spawn(t *testing.T) {
	t.Helper()
	// Each process gets its own collector, even when the name is reused.
	f.stats = testkit.NewTestMailboxStats(nil)
	var err error
	props := actor.PropsFromProducer(f.producer, f.propsOptions...)
	props.Configure(testkit.WithMailboxStats(f.stats))
	f.pid, err = f.system.Root.SpawnNamed(props, "reentry-owner")
	require.NoError(t, err)
	var found bool
	f.process, found = f.system.ProcessRegistry.Get(f.pid)
	require.True(t, found)
}

func awaitReentry[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(reentryDeadline):
		t.Fatal("timed out waiting for reentry handshake")
		var zero T
		return zero
	}
}

func (f *reentryFixture) barrier(t *testing.T) {
	t.Helper()
	observation, err := f.stats.Barrier(reentryDeadline)
	require.NoError(t, err)
	require.NoError(t, observation.ExpectEmpty())
}

func (f *reentryFixture) future(t *testing.T, timeout time.Duration) actor.Future {
	t.Helper()
	future := actor.NewFuture(f.system, timeout)
	t.Cleanup(func() { f.system.Root.Stop(future.PID()) })
	return future
}

func (f *reentryFixture) request(t *testing.T, pending actor.Future, instance int) (*reentryRequest, actor.Future) {
	t.Helper()
	request := &reentryRequest{future: pending}
	response := f.future(t, reentryDeadline)
	envelope := &actor.MessageEnvelope{Message: request, Sender: response.PID()}
	envelope.SetHeader("request-id", "original request")
	f.system.Root.Send(f.pid, envelope)
	require.Equal(t, instance, awaitReentry(t, f.registered))
	return request, response
}

func (f *reentryFixture) delayReply(t *testing.T, pending actor.Future) {
	t.Helper()
	cancel := f.timers.SendOnce(time.Second, pending.PID(), "reply")
	t.Cleanup(cancel)
	require.Equal(t, scheduler.TimerRegistration{
		Operation: scheduler.OperationSendOnce, Delay: time.Second,
	}, awaitReentry(t, f.registrations))
}

// Read after a barrier for completed work, or while a gate holds the mailbox
// to check that no callback bypassed it. A synchronous clock advance orders the
// future's enqueue before the marker; Result alone can wake before that enqueue.
func (f *reentryFixture) takeCallbacks() []reentryCallback {
	var callbacks []reentryCallback
	for {
		select {
		case callback := <-f.callbacks:
			callbacks = append(callbacks, callback)
		default:
			return callbacks
		}
	}
}

func (f *reentryFixture) expectLiveCallback(t *testing.T, request *reentryRequest, response actor.Future, instance int) {
	t.Helper()
	result, err := response.Result()
	require.NoError(t, err)
	require.Equal(t, "reply", result)
	f.barrier(t)
	callbacks := f.takeCallbacks()
	require.Len(t, callbacks, 1, "live continuation must run exactly once")
	callback := callbacks[0]
	assert.Equal(t, instance, callback.owner)
	assert.Equal(t, instance, callback.current)
	assert.Same(t, request, callback.message)
	assert.Equal(t, response.PID(), callback.sender)
	assert.Equal(t, "original request", callback.header)
	assert.Equal(t, "reply", callback.result)
	assert.NoError(t, callback.err)
	assert.False(t, callback.inReceive, "continuation must run in a later mailbox turn")
}

func (f *reentryFixture) freshRequest(t *testing.T, instance int) {
	t.Helper()
	pending := f.future(t, -1)
	request, response := f.request(t, pending, instance)
	f.system.Root.Send(pending.PID(), "reply")
	f.expectLiveCallback(t, request, response, instance)
}

// TestReenterAfterLiveFuture preserves context for both completion paths.
func TestReenterAfterLiveFuture(t *testing.T) {
	for _, completed := range []bool{false, true} {
		t.Run(fmt.Sprintf("already_completed_%t", completed), func(t *testing.T) {
			f := newReentryFixture(t)
			pending := f.future(t, -1)
			if completed {
				f.system.Root.Send(pending.PID(), "reply")
			}
			request, response := f.request(t, pending, 1)
			if !completed {
				f.delayReply(t, pending)
				f.barrier(t)
				require.Empty(t, f.takeCallbacks())
				f.clock.Advance(time.Second)
			}
			f.expectLiveCallback(t, request, response, 1)
		})
	}
}

// TestReenterAfterLiveCallbackWaitsForMailbox checks that completing a pending
// future cannot run actor code while another Receive invocation holds the turn.
func TestReenterAfterLiveCallbackWaitsForMailbox(t *testing.T) {
	f := newReentryFixture(t)
	pending := f.future(t, -1)
	request, response := f.request(t, pending, 1)
	f.delayReply(t, pending)
	turn := newReentryGate(t)
	f.system.Root.Send(f.pid, turn)
	awaitReentry(t, turn.entered)
	f.clock.Advance(time.Second)
	assert.Empty(t, f.takeCallbacks(), "continuation bypassed the occupied mailbox")
	turn.unblock()
	f.expectLiveCallback(t, request, response, 1)
}

// TestReenterAfterLateReplyAfterRestart repeats the regression under the
// canonical actor race suite. All ordering uses handshakes and barriers.
func TestReenterAfterLateReplyAfterRestart(t *testing.T) {
	for iteration := 0; iteration < 20; iteration++ {
		t.Run(fmt.Sprintf("iteration_%02d", iteration), func(t *testing.T) {
			f := newReentryFixture(t)
			pending := f.future(t, -1)
			f.request(t, pending, 1)
			f.delayReply(t, pending)
			f.barrier(t)

			f.process.SendSystemMessage(f.pid, &actor.Restart{})
			require.Equal(t, 2, awaitReentry(t, f.started))
			f.clock.Advance(time.Second)
			f.barrier(t)
			assert.Empty(t, f.takeCallbacks(), "old actor continuation ran after replacement")
			f.freshRequest(t, 2)
		})
	}
}

// TestReenterAfterQueuedAcrossRestart queues the completion before replacement
// begins, behind a Restart system entry while the original actor holds a turn.
func TestReenterAfterQueuedAcrossRestart(t *testing.T) {
	f := newReentryFixture(t)
	pending := f.future(t, -1)
	f.request(t, pending, 1)
	f.delayReply(t, pending)
	turn := newReentryGate(t)
	f.system.Root.Send(f.pid, turn)
	awaitReentry(t, turn.entered)
	f.process.SendSystemMessage(f.pid, &actor.Restart{})
	f.clock.Advance(time.Second)
	turn.unblock()
	require.Equal(t, 2, awaitReentry(t, f.started))
	f.barrier(t)
	assert.Empty(t, f.takeCallbacks(), "queued continuation outlived its actor instance")
	f.freshRequest(t, 2)
}

// TestReenterAfterQueuedAcrossStop dispatches the queued completion only after
// termination, when its original actor object is still retained by the context.
func TestReenterAfterQueuedAcrossStop(t *testing.T) {
	f := newReentryFixture(t)
	pending := f.future(t, -1)
	f.request(t, pending, 1)
	f.delayReply(t, pending)
	turn := newReentryGate(t)
	f.system.Root.Send(f.pid, turn)
	awaitReentry(t, turn.entered)
	stopped := f.system.Root.StopFuture(f.pid)
	f.clock.Advance(time.Second)
	turn.unblock()
	require.NoError(t, stopped.Wait())
	f.barrier(t)
	assert.Empty(t, f.takeCallbacks(), "queued continuation ran after the actor stopped")
}

// TestReenterAfterLateReplyAfterPIDReuse checks that a new process at the same
// name cannot inherit a stopped actor's continuation through its original PID.
func TestReenterAfterLateReplyAfterPIDReuse(t *testing.T) {
	f := newReentryFixture(t)
	originalPID := f.pid
	pending := f.future(t, -1)
	f.request(t, pending, 1)
	f.delayReply(t, pending)
	require.NoError(t, f.system.Root.StopFuture(f.pid).Wait())
	f.barrier(t)
	f.spawn(t)
	require.Equal(t, originalPID.Id, f.pid.Id)
	require.Equal(t, 2, awaitReentry(t, f.started))
	f.clock.Advance(time.Second)
	f.barrier(t)
	assert.Empty(t, f.takeCallbacks(), "replacement process inherited the stopped actor's continuation")
	f.freshRequest(t, 2)
}

// TestReenterAfterCompletionDuringTeardown holds a child in Stopping so the
// parent's completion is dispatched while replacement or termination is pending.
func TestReenterAfterCompletionDuringTeardown(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart_%t", restart), func(t *testing.T) {
			f := newReentryFixture(t)
			pending := f.future(t, -1)
			f.request(t, pending, 1)
			f.delayReply(t, pending)
			child := &reentryChild{stopping: newReentryGate(t)}
			f.system.Root.Send(f.pid, child)
			f.barrier(t)
			var stopped actor.Future
			if restart {
				f.process.SendSystemMessage(f.pid, &actor.Restart{})
			} else {
				stopped = f.system.Root.StopFuture(f.pid)
			}
			awaitReentry(t, child.stopping.entered)
			f.clock.Advance(time.Second)
			f.barrier(t)
			assert.Empty(t, f.takeCallbacks(), "continuation ran during actor teardown")
			child.stopping.unblock()
			if restart {
				require.Equal(t, 2, awaitReentry(t, f.started))
				f.freshRequest(t, 2)
			} else {
				require.NoError(t, stopped.Wait())
			}
		})
	}
}
