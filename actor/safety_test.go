package actor

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoundedDropping_DoesNotSpinAfterDrop(t *testing.T) {
	for _, size := range []int{0, 1, 2, 4} {
		t.Run(fmt.Sprintf("size_%d", size), func(t *testing.T) {
			sys := NewActorSystem()
			gate := make(chan struct{})
			var received atomic.Int32

			props := PropsFromFunc(func(ctx Context) {
				if _, ok := ctx.Message().(int); ok {
					<-gate
					received.Add(1)
				}
			}, WithMailbox(BoundedDropping(size)))

			pid := sys.Root.Spawn(props)
			defer func() { _ = sys.Root.StopFuture(pid).Wait() }()

			// Enqueue many messages while the actor is blocked on gate so drops occur.
			for i := 0; i < 25; i++ {
				sys.Root.Send(pid, i)
			}
			close(gate)

			proc, ok := sys.ProcessRegistry.GetLocal(pid.Id)
			require.True(t, ok)
			ap, ok := proc.(*ActorProcess)
			require.True(t, ok)

			require.Eventually(t, func() bool {
				return ap.mailbox.UserMessageCount() == 0 && received.Load() > 0
			}, 2*time.Second, 10*time.Millisecond, "mailbox userMessages counter must drain to 0 without spinning")
		})
	}
}

// futureWaiterLock observes when Result releases the lock in cond.Wait. The
// responder stays gated until every reader has registered for the broadcast.
type futureWaiterLock struct {
	sync.Mutex
	waiting chan struct{}
}

// Unlock releases the mutex and reports waiter readiness without blocking sends.
func (l *futureWaiterLock) Unlock() {
	l.Mutex.Unlock()
	select {
	case l.waiting <- struct{}{}:
	default:
	}
}

// TestFuture_RequestFutureRespondMultipleWaiters protects actor-to-actor response
// publication and broadcast to readers already blocked on the same Future.
func TestFuture_RequestFutureRespondMultipleWaiters(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()

	const waiters = 5
	lock := &futureWaiterLock{waiting: make(chan struct{}, waiters)}
	releaseResponse := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseResponse) }) }
	defer release()
	response := &struct{ value string }{value: "response from actor"}
	type outcome struct {
		message interface{}
		err     error
	}
	results := make(chan outcome, waiters)
	futureReady := make(chan Future, 1)

	responder := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
		if _, ok := ctx.Message().(string); ok {
			<-releaseResponse
			ctx.Respond(response)
		}
	}))
	defer sys.Root.Stop(responder)
	requester := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
		if _, ok := ctx.Message().(string); ok {
			pending := ctx.RequestFuture(responder, "request", -1)
			// With the timer disabled and response gated, no other goroutine can
			// access the future until it is published below.
			pending.(*future).cond.L = lock
			futureReady <- pending
			message, err := pending.Result()
			results <- outcome{message, err}
		}
	}))
	defer sys.Root.Stop(requester)
	sys.Root.Send(requester, "start")

	// This deadline only bounds a hung regression; it asserts no response speed.
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	var pending Future
	select {
	case pending = <-futureReady:
	case <-deadline.C:
		t.Fatal("requester did not create its future")
	}

	for i := 1; i < waiters; i++ {
		go func() {
			message, err := pending.Result()
			results <- outcome{message, err}
		}()
	}

	for i := 0; i < waiters; i++ {
		select {
		case <-lock.waiting:
		case <-deadline.C:
			t.Fatal("Future readers did not enter their waits")
		}
	}
	release()

	for i := 0; i < waiters; i++ {
		select {
		case result := <-results:
			require.NoError(t, result.err)
			assert.Same(t, response, result.message)
		case <-deadline.C:
			t.Fatal("responding actor did not wake every Future reader")
		}
	}
	message, err := pending.Result()
	require.NoError(t, err)
	assert.Same(t, response, message)
}

func TestFuture_DoesNotOverwriteAfterCompletion(t *testing.T) {
	sys := NewActorSystem()
	f := NewFuture(sys, 2*time.Second)

	ref, ok := sys.ProcessRegistry.Get(f.PID())
	require.True(t, ok)
	fp, ok := ref.(*futureProcess)
	require.True(t, ok)

	fp.SendUserMessage(f.PID(), "first")
	fp.SendUserMessage(f.PID(), "second")

	res, err := f.Result()
	require.NoError(t, err)
	assert.Equal(t, "first", res)
}

// TestFuture_ConcurrentCompletionKeepsWinningResult protects the winning response
// against competing responses and later user or system deliveries.
func TestFuture_ConcurrentCompletionKeepsWinningResult(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	pending := NewFuture(sys, -1)
	process, ok := sys.ProcessRegistry.Get(pending.PID())
	require.True(t, ok)
	completion, ok := process.(*futureProcess)
	require.True(t, ok)

	start := make(chan struct{})
	done := make(chan struct{}, 2)
	for _, message := range []string{"first", "second"} {
		go func(message string) {
			<-start
			completion.SendUserMessage(pending.PID(), message)
			done <- struct{}{}
		}(message)
	}
	close(start)
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-deadline.C:
			t.Fatal("competing Future completions did not finish")
		}
	}

	winner, err := pending.Result()
	require.NoError(t, err)
	require.Contains(t, []string{"first", "second"}, winner)
	// Retain the process reference so late deliveries reach the completion
	// guard even after the winning response removed it from the registry.
	completion.SendUserMessage(pending.PID(), &DeadLetterResponse{})
	completion.SendSystemMessage(pending.PID(), "late system message")
	message, err := pending.Result()
	require.NoError(t, err)
	assert.Equal(t, winner, message)
}

func TestReceiveTimeout_DoesNotInvokeSenderMiddlewareFromTimer(t *testing.T) {
	sys := NewActorSystem()
	timedOut := make(chan struct{}, 2)
	var senderMiddlewareCalls atomic.Int32

	props := PropsFromFunc(func(ctx Context) {
		switch ctx.Message().(type) {
		case *Started:
			ctx.SetReceiveTimeout(15 * time.Millisecond)
		case *ReceiveTimeout:
			timedOut <- struct{}{}
		}
	}, WithSenderMiddleware(func(next SenderFunc) SenderFunc {
		return func(c SenderContext, target *PID, envelope *MessageEnvelope) {
			senderMiddlewareCalls.Add(1)
			// Accessing MessageHeader from a timer goroutine previously raced or panicked.
			_ = c.MessageHeader()
			next(c, target, envelope)
		}
	}))

	pid := sys.Root.Spawn(props)
	defer func() { _ = sys.Root.StopFuture(pid).Wait() }()

	select {
	case <-timedOut:
	case <-time.After(2 * time.Second):
		t.Fatal("expected ReceiveTimeout message")
	}
	assert.Equal(t, int32(0), senderMiddlewareCalls.Load())
}

func TestPIDAndPIDSet_NilSafety(t *testing.T) {
	sys := NewActorSystem()
	pid := NewPID("nonhost", "actor-1")

	var nilPID *PID
	assert.True(t, nilPID.Equal(nil))
	assert.False(t, nilPID.Equal(pid))
	assert.False(t, pid.Equal(nil))
	assert.NotNil(t, nilPID.ref(sys))

	set := NewPIDSet(nil, pid)
	assert.Equal(t, 1, set.Len())
	assert.False(t, set.Contains(nil))
	assert.False(t, set.Remove(nil))
	set.Add(nil)
	assert.Equal(t, 1, set.Len())

	assert.NotPanics(t, func() {
		sys.ProcessRegistry.Remove(nil)
		sys.DeadLetter.SendSystemMessage(pid, &Watch{Watcher: nil})
	})
}

func TestThrottler_NonPositivePeriodAndNilCallbackDoNotPanic(t *testing.T) {
	assert.NotPanics(t, func() {
		th1 := NewThrottle(5, 0, nil)
		assert.Equal(t, Open, th1())

		th2 := NewThrottleWithLogger(nil, 5, -time.Second, nil)
		assert.Equal(t, Open, th2())

		th3 := NewThrottle(1, 20*time.Millisecond, nil)
		assert.Equal(t, Closing, th3())
		assert.Equal(t, Closed, th3())
		require.Eventually(t, func() bool {
			return th3() != Closed
		}, time.Second, 5*time.Millisecond)
	})
}

func TestDeduplicationContext_CleanupAndExpiry(t *testing.T) {
	sys := NewActorSystem()
	var count atomic.Int32

	props := PropsFromFunc(func(ctx Context) {
		if _, ok := ctx.Message().(string); ok {
			count.Add(1)
			ctx.Respond(count.Load())
		}
	}, WithContextDecorator(DeduplicationContext(func(m interface{}) string {
		if s, ok := m.(string); ok {
			return s
		}
		return ""
	}, 150*time.Millisecond)))

	pid := sys.Root.Spawn(props)
	defer func() { _ = sys.Root.StopFuture(pid).Wait() }()

	res, err := sys.Root.RequestFuture(pid, "key-1", time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, int32(1), res)

	// Duplicate within TTL should be ignored.
	sys.Root.Send(pid, "key-1")
	res, err = sys.Root.RequestFuture(pid, "key-2", time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, int32(2), res)

	// After TTL expires, key-1 should be processed again.
	time.Sleep(200 * time.Millisecond)
	res, err = sys.Root.RequestFuture(pid, "key-1", time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, int32(3), res)
}

func TestGuardianProcess_SendUserMessageDoesNotPanic(t *testing.T) {
	sys := NewActorSystem()
	guardianPID := sys.Guardians.getGuardianPid(RestartingSupervisorStrategy())
	require.NotNil(t, guardianPID)

	assert.NotPanics(t, func() {
		sys.Root.Send(guardianPID, "unexpected-user-message")
	})
}
