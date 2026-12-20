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

func TestFuture_BroadcastMultipleWaiters(t *testing.T) {
	sys := NewActorSystem()
	f := NewFuture(sys, 2*time.Second)

	const waiters = 5
	var wg sync.WaitGroup
	wg.Add(waiters)
	results := make(chan interface{}, waiters)

	for i := 0; i < waiters; i++ {
		go func() {
			defer wg.Done()
			res, err := f.Result()
			if err == nil {
				results <- res
			}
		}()
	}

	time.Sleep(20 * time.Millisecond)
	sys.Root.Send(f.PID(), "ok")

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for all Future waiters to wake up")
	}

	assert.Len(t, results, waiters)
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

func TestReceiveTimeout_StaleTriggerIgnored(t *testing.T) {
	sys := NewActorSystem()
	var timeoutCount atomic.Int32
	ready := make(chan struct{})

	props := PropsFromFunc(func(ctx Context) {
		switch ctx.Message().(type) {
		case *Started:
			ctx.SetReceiveTimeout(500 * time.Millisecond)
			ctx.CancelReceiveTimeout()
			close(ready)
		case *ReceiveTimeout:
			timeoutCount.Add(1)
		case string:
			ctx.Respond("ok")
		}
	})

	pid := sys.Root.Spawn(props)
	defer func() { _ = sys.Root.StopFuture(pid).Wait() }()
	<-ready

	// Inject a stale generation trigger directly; it must be dropped.
	pid.sendUserMessage(sys, receiveTimeoutTriggered{gen: 1})
	res, err := sys.Root.RequestFuture(pid, "ping", time.Second).Result()
	require.NoError(t, err)
	assert.Equal(t, "ok", res)
	assert.Equal(t, int32(0), timeoutCount.Load())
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
