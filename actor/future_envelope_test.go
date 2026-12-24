package actor

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResultWithEnvelope_ActorReply(t *testing.T) {
	for _, test := range []struct {
		name    string
		wrapped bool
		header  messageHeader
		payload interface{}
		err     error
	}{
		{name: "headers", wrapped: true, header: messageHeader{"correlation-id": "reply-42"}, payload: "reply"},
		{name: "absent headers", wrapped: true, payload: "reply"},
		{name: "empty headers", wrapped: true, header: messageHeader{}, payload: "reply"},
		{name: "plain reply", payload: "reply"},
		{name: "nil payload", wrapped: true, header: messageHeader{"correlation-id": "reply-42"}},
		{name: "dead letter", payload: &DeadLetterResponse{}, err: ErrDeadLetter},
		{name: "enveloped dead letter", wrapped: true, header: messageHeader{"ignored": "header"}, payload: &DeadLetterResponse{}, err: ErrDeadLetter},
	} {
		t.Run(test.name, func(t *testing.T) {
			sys := NewActorSystem()
			defer sys.Shutdown()
			responder := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
				if ctx.Message() != "request" {
					return
				}
				if test.wrapped {
					ctx.Respond(&MessageEnvelope{Header: test.header, Message: test.payload, Sender: ctx.Self()})
				} else {
					ctx.Respond(test.payload)
				}
			}))
			defer func() { _ = sys.Root.StopFuture(responder).Wait() }()
			pending := sys.Root.RequestFuture(responder, "request", 5*time.Second)

			reply, err := ResultWithEnvelope(pending)
			require.ErrorIs(t, err, test.err)
			payload, resultErr := pending.Result()
			require.ErrorIs(t, resultErr, test.err)
			assert.ErrorIs(t, pending.Wait(), test.err)
			_, registered := sys.ProcessRegistry.GetLocal(pending.PID().Id)
			assert.False(t, registered, "future must be removed before readers return")
			if test.err != nil {
				assert.Nil(t, reply)
				assert.Nil(t, payload)
				return
			}
			require.NotNil(t, reply)
			assert.Equal(t, test.payload, payload)
			assert.Equal(t, test.payload, reply.Message)
			assert.Equal(t, test.header, reply.Header)
			if test.wrapped {
				assert.Equal(t, responder, reply.Sender)
			} else {
				assert.Nil(t, reply.Sender)
			}
		})
	}
}

func TestResultWithEnvelope_UnreachablePID(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	pending := sys.Root.RequestFuture(NewPID(sys.Address(), "missing-actor"), "request", 5*time.Second)
	reply, err := ResultWithEnvelope(pending)
	assert.ErrorIs(t, err, ErrDeadLetter)
	assert.Nil(t, reply)
	payload, err := pending.Result()
	assert.ErrorIs(t, err, ErrDeadLetter)
	assert.Nil(t, payload)
}

func TestResultWithEnvelope_OwnsEnvelopeAndHeaders(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	pending := NewFuture(sys, -1)
	process, ok := sys.ProcessRegistry.Get(pending.PID())
	require.True(t, ok)
	payload := &EchoResponse{}
	sender := NewPID(sys.Address(), "reply-sender")
	original := &MessageEnvelope{Message: payload, Sender: sender}
	original.SetHeader("correlation-id", "original")
	sys.Root.Send(pending.PID(), original)

	// Sending to a future is synchronous. Subsequent sender mutations must not
	// change the snapshot retained by the completed future.
	original.SetHeader("correlation-id", "sender mutation")
	original.Message = "changed"
	original.Sender = nil
	process.SendUserMessage(pending.PID(), &MessageEnvelope{Header: messageHeader{"loser": "ignored"}, Message: "duplicate"})
	first, err := ResultWithEnvelope(pending)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, "original", first.GetHeader("correlation-id"))
	assert.Same(t, payload, first.Message)
	assert.Same(t, sender, first.Sender)
	first.SetHeader("correlation-id", "reader mutation")
	first.Message = "changed again"
	first.Sender = nil

	second, err := ResultWithEnvelope(pending)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.NotSame(t, first, second)
	assert.Equal(t, "original", second.GetHeader("correlation-id"))
	assert.Empty(t, second.GetHeader("loser"))
	assert.Same(t, payload, second.Message)
	assert.Same(t, sender, second.Sender)
	result, err := pending.Result()
	require.NoError(t, err)
	assert.Same(t, payload, result)
}

func TestResultWithEnvelope_SystemReplyKeepsPayload(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	pending := NewFuture(sys, -1)
	process, ok := sys.ProcessRegistry.Get(pending.PID())
	require.True(t, ok)
	payload := &MessageEnvelope{Header: messageHeader{"nested": "payload"}, Message: "system reply"}
	process.SendSystemMessage(pending.PID(), payload)
	reply, err := ResultWithEnvelope(pending)
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Nil(t, reply.Header)
	assert.Same(t, payload, reply.Message)
	result, err := pending.Result()
	require.NoError(t, err)
	assert.Same(t, payload, result)
}

func TestResultWithEnvelope_TimeoutIgnoresLateReply(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	pending := NewFuture(sys, time.Hour)
	process, ok := sys.ProcessRegistry.Get(pending.PID())
	require.True(t, ok)
	completion := process.(*futureProcess)
	completion.t.Reset(0)
	require.ErrorIs(t, pending.Wait(), ErrTimeout)
	_, registered := sys.ProcessRegistry.GetLocal(pending.PID().Id)
	assert.False(t, registered)

	completion.SendUserMessage(pending.PID(), &MessageEnvelope{Header: messageHeader{"late": "ignored"}, Message: "late reply"})
	completion.SendSystemMessage(pending.PID(), "late system reply")
	reply, err := ResultWithEnvelope(pending)
	assert.ErrorIs(t, err, ErrTimeout)
	assert.Nil(t, reply)
}

func TestResultWithEnvelope_ConcurrentCompletion(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	// This deadline only bounds a hung regression; it asserts no response speed.
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	const waiterCount = 6
	type outcome struct {
		kind       int
		payload    interface{}
		reply      *MessageEnvelope
		err        error
		registered bool
	}

	// Repeat inside the test so the canonical single race pass exercises many
	// timeout/reply interleavings. Readiness gates replace scheduling sleeps.
	for iteration := 0; iteration < 100; iteration++ {
		pending := NewFuture(sys, time.Hour)
		process, ok := sys.ProcessRegistry.Get(pending.PID())
		require.True(t, ok)
		completion := process.(*futureProcess)
		timer := completion.t
		lock := &futureWaiterLock{waiting: make(chan struct{}, waiterCount)}
		completion.cond.L = lock
		results := make(chan outcome, waiterCount)
		for waiter := 0; waiter < waiterCount; waiter++ {
			go func(kind int) {
				result := outcome{kind: kind}
				switch kind {
				case 0:
					result.err = pending.Wait()
				case 1:
					result.payload, result.err = pending.Result()
				default:
					result.reply, result.err = ResultWithEnvelope(pending)
				}
				_, result.registered = sys.ProcessRegistry.GetLocal(pending.PID().Id)
				results <- result
			}(waiter)
		}
		for waiter := 0; waiter < waiterCount; waiter++ {
			select {
			case <-lock.waiting:
			case <-deadline.C:
				t.Fatal("future readers did not enter their waits")
			}
		}

		start := make(chan struct{})
		var contenders sync.WaitGroup
		contenders.Add(3)
		go func() {
			defer contenders.Done()
			<-start
			// Use the real timeout callback installed by NewFuture.
			timer.Reset(0)
		}()
		for _, value := range []string{"first", "second"} {
			go func(value string) {
				defer contenders.Done()
				<-start
				completion.SendUserMessage(pending.PID(), &MessageEnvelope{Header: messageHeader{"winner": value}, Message: value})
			}(value)
		}
		close(start)

		observed := make([]outcome, 0, waiterCount)
		for waiter := 0; waiter < waiterCount; waiter++ {
			select {
			case result := <-results:
				observed = append(observed, result)
			case <-deadline.C:
				t.Fatal("competing completions did not wake every future reader")
			}
		}
		contenders.Wait()
		winner, winnerErr := pending.Result()
		if winnerErr != nil {
			require.ErrorIs(t, winnerErr, ErrTimeout)
			assert.Nil(t, winner)
		} else {
			require.Contains(t, []string{"first", "second"}, winner)
		}
		for _, result := range observed {
			assert.ErrorIs(t, result.err, winnerErr)
			assert.False(t, result.registered, "future PID remained after a waiter returned")
			if result.kind == 1 {
				assert.Equal(t, winner, result.payload)
			}
			if result.kind < 2 {
				continue
			}
			if winnerErr != nil {
				assert.Nil(t, result.reply)
				continue
			}
			require.NotNil(t, result.reply)
			assert.Equal(t, winner, result.reply.Message)
			assert.Equal(t, winner, result.reply.GetHeader("winner"))
			assert.Empty(t, result.reply.GetHeader("reader"))
			result.reply.SetHeader("reader", "private mutation")
		}

		// Keep the process reference to exercise the guard after registry removal.
		completion.SendUserMessage(pending.PID(), &MessageEnvelope{Header: messageHeader{"late": "ignored"}, Message: "late"})
		completion.SendUserMessage(pending.PID(), &DeadLetterResponse{})
		completion.SendSystemMessage(pending.PID(), "late system reply")
		reply, err := ResultWithEnvelope(pending)
		assert.ErrorIs(t, err, winnerErr)
		if winnerErr != nil {
			assert.Nil(t, reply)
		} else {
			require.NotNil(t, reply)
			assert.Equal(t, winner, reply.Message)
			assert.Equal(t, messageHeader{"winner": winner.(string)}, reply.Header)
		}
	}
}

func TestResultWithEnvelope_PipeToAndReenterAfterKeepPayload(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	piped := NewFuture(sys, 5*time.Second)
	responder := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
		if ctx.Message() == "request" {
			ctx.Respond(&MessageEnvelope{Header: messageHeader{"reply-id": "42"}, Message: "payload"})
		}
	}))
	defer func() { _ = sys.Root.StopFuture(responder).Wait() }()
	type response struct {
		payload interface{}
		reply   *MessageEnvelope
		err     error
	}
	requester := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
		if ctx.Message() == "start" {
			pending := ctx.RequestFuture(responder, "request", 5*time.Second)
			pending.PipeTo(piped.PID())
			ctx.ReenterAfter(pending, func(payload interface{}, err error) {
				if err != nil {
					ctx.Respond(response{err: err})
					return
				}
				reply, replyErr := ResultWithEnvelope(pending)
				ctx.Respond(response{payload: payload, reply: reply, err: replyErr})
			})
		}
	}))
	defer func() { _ = sys.Root.StopFuture(requester).Wait() }()
	result, err := sys.Root.RequestFuture(requester, "start", 5*time.Second).Result()
	require.NoError(t, err)
	reentry := result.(response)
	require.NoError(t, reentry.err)
	assert.Equal(t, "payload", reentry.payload)
	require.NotNil(t, reentry.reply)
	assert.Equal(t, "42", reentry.reply.GetHeader("reply-id"))

	pipeReply, err := ResultWithEnvelope(piped)
	require.NoError(t, err)
	require.NotNil(t, pipeReply)
	assert.Equal(t, "payload", pipeReply.Message)
	assert.Nil(t, pipeReply.Header)
}

// legacyResultFuture implements the original Future interface independently of
// the package's concrete future, as existing user implementations may do.
type legacyResultFuture struct {
	message interface{}
	err     error
}

func (*legacyResultFuture) PID() *PID                      { return nil }
func (*legacyResultFuture) PipeTo(...*PID)                 {}
func (f *legacyResultFuture) Wait() error                  { return f.err }
func (f *legacyResultFuture) Result() (interface{}, error) { return f.message, f.err }

func TestResultWithEnvelope_CustomFuture(t *testing.T) {
	original := &MessageEnvelope{Header: messageHeader{"reply-id": "42"}, Message: "payload"}
	for _, message := range []interface{}{"plain", original} {
		reply, err := ResultWithEnvelope(&legacyResultFuture{message: message})
		require.NoError(t, err)
		require.NotNil(t, reply)
		if message == original {
			assert.Equal(t, "42", reply.GetHeader("reply-id"))
			reply.SetHeader("reply-id", "changed")
			assert.Equal(t, "42", original.GetHeader("reply-id"))
		} else {
			assert.Equal(t, message, reply.Message)
			assert.Nil(t, reply.Header)
		}
	}
	reply, err := ResultWithEnvelope(&legacyResultFuture{message: original, err: ErrTimeout})
	assert.ErrorIs(t, err, ErrTimeout)
	assert.Nil(t, reply)
}
