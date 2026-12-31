package actor

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFuture_PipeTo_Message(t *testing.T) {
	a1, p1 := spawnMockProcess("a1")
	a2, p2 := spawnMockProcess("a2")
	a3, p3 := spawnMockProcess("a3")
	defer func() {
		removeMockProcess(a1)
		removeMockProcess(a2)
		removeMockProcess(a3)
	}()

	f := NewFuture(system, 1*time.Second)

	p1.On("SendUserMessage", a1, "hello")
	p2.On("SendUserMessage", a2, "hello")
	p3.On("SendUserMessage", a3, "hello")

	f.PipeTo(a1)
	f.PipeTo(a2)
	f.PipeTo(a3)

	rootContext.Send(f.PID(), "hello")
	p1.AssertExpectations(t)
	p2.AssertExpectations(t)
	p3.AssertExpectations(t)
}

func TestFuture_PipeTo_TimeoutSendsError(t *testing.T) {
	sys := NewActorSystem()
	defer sys.Shutdown()
	delivered := make(chan error, 1)
	recipient := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
		if err, ok := ctx.Message().(error); ok {
			delivered <- err
		}
	}))
	defer sys.Root.Stop(recipient)

	pending := NewFuture(sys, 10*time.Millisecond)
	pending.PipeTo(recipient)

	// Observe delivery explicitly; Wait does not wait for recipient processing.
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	select {
	case err := <-delivered:
		assert.ErrorIs(t, err, ErrTimeout)
	case <-deadline.C:
		t.Fatal("future timeout did not reach its pipe recipient")
	}
	assert.ErrorIs(t, pending.Wait(), ErrTimeout)
}

func TestFuture_PipeTo_SynchronousRecipientReadsSource(t *testing.T) {
	for _, test := range []struct {
		name   string
		reply  interface{}
		result interface{}
		piped  interface{}
		err    error
		late   bool
	}{
		{name: "pending payload", reply: "payload", result: "payload", piped: "payload"},
		{name: "late payload", reply: "payload", result: "payload", piped: "payload", late: true},
		{name: "pending error", reply: &DeadLetterResponse{}, piped: ErrDeadLetter, err: ErrDeadLetter},
		{name: "late error", reply: &DeadLetterResponse{}, piped: ErrDeadLetter, err: ErrDeadLetter, late: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			sys := NewActorSystem()
			defer sys.Shutdown()
			pending := NewFuture(sys, -1)
			type observation struct {
				piped  interface{}
				result interface{}
				err    error
				wait   error
			}
			observed := make(chan observation, 1)
			recipient := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
				if ctx.Message() == test.piped {
					result, err := pending.Result()
					observed <- observation{ctx.Message(), result, err, pending.Wait()}
				}
			}, WithDispatcher(NewSynchronizedDispatcher(300))))
			defer sys.Root.Stop(recipient)
			if !test.late {
				pending.PipeTo(recipient)
			}
			done := make(chan struct{})
			go func() {
				sys.Root.Send(pending.PID(), test.reply)
				if test.late {
					pending.PipeTo(recipient)
				}
				close(done)
			}()

			// This deadline only bounds a hung regression, not response speed.
			deadline := time.NewTimer(10 * time.Second)
			defer deadline.Stop()
			select {
			case got := <-observed:
				assert.Equal(t, test.piped, got.piped)
				assert.Equal(t, test.result, got.result)
				assert.Equal(t, test.err, got.err)
				assert.Equal(t, test.err, got.wait)
			case <-deadline.C:
				t.Fatal("synchronous pipe recipient could not read its source future")
			}
			select {
			case <-done:
			case <-deadline.C:
				t.Fatal("future reply and pipe delivery did not finish")
			}
			result, err := pending.Result()
			assert.Equal(t, test.result, result)
			assert.Equal(t, test.err, err)
		})
	}
}

func TestNewFuture_TimeoutNoRace(t *testing.T) {

	future := NewFuture(system, 1*time.Microsecond)
	a := rootContext.Spawn(PropsFromFunc(func(context Context) {
		switch context.Message().(type) {
		case *Started:
			context.Send(future.PID(), EchoResponse{})
		}
	}))
	_ = rootContext.StopFuture(a).Wait()
	_, _ = future.Result()
}

func assertFutureSuccess(future Future, t *testing.T) interface{} {
	res, err := future.Result()
	assert.NoError(t, err, "timed out")
	return res
}

func TestFuture_Result_DeadLetterResponse(t *testing.T) {
	a := assert.New(t)

	future := NewFuture(system, 1*time.Second)
	rootContext.Send(future.PID(), &DeadLetterResponse{})
	resp, err := future.Result()
	a.Equal(ErrDeadLetter, err)
	a.Nil(resp)
}

func TestFuture_Result_Timeout(t *testing.T) {
	a := assert.New(t)

	future := NewFuture(system, 1*time.Second)
	resp, err := future.Result()
	a.Equal(ErrTimeout, err)
	a.Nil(resp)
}

func TestFuture_Result_Success(t *testing.T) {
	a := assert.New(t)

	future := NewFuture(system, 1*time.Second)
	rootContext.Send(future.PID(), EchoResponse{})
	resp := assertFutureSuccess(future, t)
	a.Equal(EchoResponse{}, resp)
}

func testWork(ctx Context) {
	if _, ok := ctx.Message().(string); ok {
		ctx.Respond("pong")
	}
}

func BenchmarkProto(b *testing.B) {
	system := NewActorSystem()
	pid := system.Root.Spawn(PropsFromFunc(testWork))
	for i := 0; i < b.N; i++ {
		_, err := system.Root.RequestFuture(pid, "ping", time.Second).Result()
		if err != nil {
			panic(err)
		}
	}
}
