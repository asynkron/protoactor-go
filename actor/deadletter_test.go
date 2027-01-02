package actor

import (
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeadLetterLogBudget(t *testing.T) {
	for _, test := range []struct {
		name  string
		limit int32
		want  []string
	}{
		{name: "one", limit: 1, want: []string{"first"}},
		{name: "three", limit: 3, want: []string{"first", "second", "third"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const period = time.Minute
				defer func() {
					// Drain the last one-shot timer even if an assertion fails.
					synctest.Wait()
					time.Sleep(period)
					synctest.Wait()
				}()
				logs := &supervisionLog{}
				logger := slog.New(logs)
				system := NewActorSystem(
					WithDeadLetterThrottleCount(test.limit),
					WithDeadLetterThrottleInterval(period),
					WithLoggerFactory(func(*ActorSystem) *slog.Logger { return logger }),
				)
				defer system.Shutdown()
				target := system.NewLocalPID("missing")
				for range 2 {
					start := len(logs.matching("[DeadLetter]"))
					for _, message := range []string{"first", "second", "third", "fourth", "fifth"} {
						// Local dead-letter publication and log handling are synchronous.
						system.Root.Send(target, message)
					}
					var messages []string
					// Snapshot under the recorder's lock: the reset callback also logs.
					for _, record := range logs.matching("[DeadLetter]")[start:] {
						record.Attrs(func(attribute slog.Attr) bool {
							if attribute.Key == "message" {
								messages = append(messages, attribute.Value.String())
							}
							return true
						})
					}
					require.Equal(t, test.want, messages)
					// Install and finish the reset timer using virtual time.
					synctest.Wait()
					time.Sleep(period)
					synctest.Wait()
				}
			})
		})
	}
}

func TestDeadLetterAfterStop(t *testing.T) {
	a := rootContext.Spawn(PropsFromProducer(NewBlackHoleActor))
	done := false
	sub := system.EventStream.Subscribe(func(msg interface{}) {
		if deadLetter, ok := msg.(*DeadLetterEvent); ok {
			if deadLetter.PID == a {
				done = true
			}
		}
	})
	defer system.EventStream.Unsubscribe(sub)

	_ = rootContext.StopFuture(a).Wait()

	rootContext.Send(a, "hello")

	assert.True(t, done)
}

func TestDeadLetterWatchRespondsWithTerminate(t *testing.T) {
	// create an actor
	pid := rootContext.Spawn(PropsFromProducer(NewBlackHoleActor))
	// stop id
	_ = rootContext.StopFuture(pid).Wait()
	f := NewFuture(system, testTimeout)
	// send a watch message, from our future
	pid.sendSystemMessage(system, &Watch{Watcher: f.PID()})
	assertFutureSuccess(f, t)
}
