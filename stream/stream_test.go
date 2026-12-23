package stream_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type streamReceiver[T any] interface {
	C() <-chan T
	PID() *actor.PID
	Close()
}

func assertStreamDelivery[T any](t *testing.T, system *actor.ActorSystem, s streamReceiver[T], ignored []interface{}, messages []T) {
	t.Helper()
	t.Cleanup(system.Shutdown)
	t.Cleanup(s.Close)
	// These messages must be filtered even when T is interface{}.
	for _, message := range append(ignored, &actor.Started{}, &actor.Stopping{}, &actor.Stopped{}, &actor.Restarting{}) {
		system.Root.Send(s.PID(), message)
	}
	for _, message := range messages {
		system.Root.Send(s.PID(), message)
	}
	for _, expected := range messages {
		select {
		case actual, ok := <-s.C():
			require.True(t, ok, "stream closed before delivery completed")
			assert.Equal(t, expected, actual)
		case <-time.After(5 * time.Second):
			t.Fatal("stream delivery did not complete")
		}
	}
}

func assertStreamShutdown[T any, S streamReceiver[T]](t *testing.T, newStream func(*actor.ActorSystem) S, pending T) {
	t.Helper()
	for _, scenario := range []string{"idle", "pending", "receiving", "stopped"} {
		t.Run(scenario, func(t *testing.T) {
			system := actor.NewActorSystem()
			t.Cleanup(system.Shutdown)
			entered := make(chan struct{})
			returned := make(chan struct{})
			var enteredOnce, returnedOnce sync.Once
			system.Root.WithSpawnMiddleware(func(next actor.SpawnFunc) actor.SpawnFunc {
				return func(system *actor.ActorSystem, id string, props *actor.Props, parent actor.SpawnerContext) (*actor.PID, error) {
					props.Configure(actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
						return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
							switch envelope.Message.(type) {
							case actor.AutoReceiveMessage, actor.SystemMessage:
								next(ctx, envelope)
								return
							}
							if _, ok := envelope.Message.(T); ok {
								enteredOnce.Do(func() { close(entered) })
								next(ctx, envelope)
								returnedOnce.Do(func() { close(returned) })
								return
							}
							next(ctx, envelope)
						}
					}))
					return next(system, id, props, parent)
				}
			})
			s := newStream(system)
			var failed atomic.Bool
			supervision := system.EventStream.Subscribe(func(event interface{}) {
				if failure, ok := event.(*actor.SupervisorEvent); ok && failure.Child.Equal(s.PID()) {
					failed.Store(true)
				}
			})
			defer system.EventStream.Unsubscribe(supervision)
			if scenario == "stopped" {
				require.NoError(t, system.Root.StopFuture(s.PID()).Wait())
			}
			if scenario == "pending" {
				system.Root.Send(s.PID(), pending)
				waitForStreamSignal(t, entered)
				// No consumer exists: this delivery can only return through cancellation.
				for i := 0; i < 10; i++ {
					system.Root.Send(s.PID(), pending)
				}
			}
			var senderDone, receiverDone chan struct{}
			if scenario == "receiving" {
				senderDone, receiverDone = make(chan struct{}), make(chan struct{})
				firstReceived := make(chan struct{})
				go func() {
					defer close(senderDone)
					for i := 0; i < 100; i++ {
						system.Root.Send(s.PID(), pending)
					}
				}()
				go func() {
					defer close(receiverDone)
					var received bool
					for range s.C() {
						if !received {
							received = true
							close(firstReceived)
						}
					}
				}()
				waitForStreamSignal(t, firstReceived)
			}
			var closers sync.WaitGroup
			start := make(chan struct{})
			for i := 0; i < 8; i++ {
				closers.Add(1)
				go func() {
					defer closers.Done()
					<-start
					s.Close()
				}()
			}
			close(start)
			closed := make(chan struct{})
			go func() { closers.Wait(); close(closed) }()
			waitForStreamSignal(t, closed)
			if scenario == "pending" {
				waitForStreamSignal(t, returned)
			}
			if scenario == "receiving" {
				waitForStreamSignal(t, senderDone)
				waitForStreamSignal(t, receiverDone)
			}
			_, ok := <-s.C()
			assert.False(t, ok, "all Close callers must observe closed output")
			_, registered := system.ProcessRegistry.Get(s.PID())
			assert.False(t, registered, "Close must release actor registration")
			assert.False(t, failed.Load(), "shutdown must not rely on supervision recovering a delivery panic")
			s.Close()
		})
	}
}

// Deadlines guard hangs; they do not assert product latency.
func waitForStreamSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("stream lifecycle did not complete")
	}
}
