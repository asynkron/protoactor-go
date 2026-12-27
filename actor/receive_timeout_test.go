package actor

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type receiveTimeoutDelivery struct {
	trigger receiveTimeoutTriggered
	release chan struct{}
	posted  chan struct{}
}

// Pause the real timer callback after it has checked the generation, but before
// its tick enters the mailbox. Actor messages can invalidate it in this interval.
type receiveTimeoutMailbox struct {
	Mailbox
	deliveries chan receiveTimeoutDelivery
	done       <-chan struct{}
}

func (m *receiveTimeoutMailbox) PostUserMessage(message interface{}) {
	if trigger, ok := message.(receiveTimeoutTriggered); ok {
		delivery := receiveTimeoutDelivery{trigger, make(chan struct{}), make(chan struct{})}
		select {
		case m.deliveries <- delivery:
		case <-m.done:
			return
		}
		select {
		case <-delivery.release:
		case <-m.done:
			return
		}
		m.Mailbox.PostUserMessage(message)
		close(delivery.posted)
		return
	}
	m.Mailbox.PostUserMessage(message)
}

type receiveTimeoutBarrier struct{}

func (receiveTimeoutBarrier) NotInfluenceReceiveTimeout() {}

type receiveTimeoutProbe struct {
	observed chan *MessageEnvelope
}

func (*receiveTimeoutProbe) NotInfluenceReceiveTimeout() {}

type receiveTimeoutStatus struct {
	count    int
	duration time.Duration
}

func TestReceiveTimeout_ExpiredCallbackOverlapsMessage(t *testing.T) {
	for _, operation := range []string{"reset", "cancel", "rearm", "raw", "envelope", "future"} {
		t.Run(operation, func(t *testing.T) {
			system := NewActorSystem()
			done := make(chan struct{})
			mailbox := &receiveTimeoutMailbox{
				Mailbox:    Unbounded()(),
				deliveries: make(chan receiveTimeoutDelivery),
				done:       done,
			}
			ready := make(chan *actorContext, 1)
			timeoutCount := 0
			props := PropsFromFunc(func(ctx Context) {
				switch message := ctx.Message().(type) {
				case *Started:
					ctx.SetReceiveTimeout(time.Hour)
					ready <- ctx.(*actorContext)
				case func(Context):
					message(ctx)
				case *ReceiveTimeout:
					timeoutCount++
				case receiveTimeoutBarrier:
					ctx.Respond(receiveTimeoutStatus{timeoutCount, ctx.ReceiveTimeout()})
				case *receiveTimeoutProbe:
					header := ""
					if headers := ctx.MessageHeader(); headers != nil {
						header = headers.Get("probe")
					}
					message.observed <- &MessageEnvelope{Message: ctx.Message(), Header: messageHeader{"probe": header}, Sender: ctx.Sender()}
					if ctx.Sender() != nil {
						ctx.Respond("observed")
					}
				}
			}, WithMailbox(func() Mailbox { return mailbox }))
			pid := system.Root.Spawn(props)
			t.Cleanup(func() {
				close(done)
				require.NoError(t, system.Root.StopFuture(pid).Wait())
			})

			var ctx *actorContext
			select {
			case ctx = <-ready:
			case <-time.After(5 * time.Second):
				t.Fatal("actor did not start")
			}
			status := func() receiveTimeoutStatus {
				// FIFO processing plus a non-influencing barrier observes completion
				// of the previous message, including its automatic timer reset.
				result, err := system.Root.RequestFuture(pid, receiveTimeoutBarrier{}, 5*time.Second).Result()
				require.NoError(t, err)
				return result.(receiveTimeoutStatus)
			}
			expire := func() receiveTimeoutDelivery {
				// Expire the installed timer without waiting for a wall-clock duration.
				// Only timer state is touched, under its production synchronization.
				ctx.extras.receiveTimeoutMu.Lock()
				timer := ctx.extras.receiveTimeoutTimer
				if timer != nil {
					timer.Reset(0)
				}
				ctx.extras.receiveTimeoutMu.Unlock()
				require.NotNil(t, timer)
				select {
				case delivery := <-mailbox.deliveries:
					return delivery
				case <-time.After(5 * time.Second):
					t.Fatal("timer callback did not reach the mailbox")
					return receiveTimeoutDelivery{}
				}
			}
			deliver := func(delivery receiveTimeoutDelivery) {
				close(delivery.release)
				select {
				case <-delivery.posted:
				case <-time.After(5 * time.Second):
					t.Fatal("timer callback did not enqueue its tick")
				}
			}

			require.Equal(t, receiveTimeoutStatus{0, time.Hour}, status())
			stale := expire()
			if operation == "raw" || operation == "envelope" || operation == "future" {
				probe := &receiveTimeoutProbe{observed: make(chan *MessageEnvelope, 1)}
				envelope := &MessageEnvelope{Message: probe, Header: messageHeader{"probe": "preserved"}, Sender: NewPID(system.Address(), "probe-sender")}
				var sender *PID
				header := ""
				switch operation {
				case "raw":
					system.Root.Send(pid, probe)
				case "envelope":
					sender, header = envelope.Sender, "preserved"
					system.Root.Send(pid, envelope)
				case "future":
					future := system.Root.RequestFuture(pid, envelope, 5*time.Second)
					sender, header = future.PID(), "preserved"
					result, err := future.Result()
					require.NoError(t, err)
					require.Equal(t, "observed", result)
				}
				select {
				case observed := <-probe.observed:
					require.Same(t, probe, observed.Message)
					require.Equal(t, sender, observed.Sender)
					require.Equal(t, header, observed.GetHeader("probe"))
				case <-time.After(5 * time.Second):
					t.Fatal("marked message was not delivered")
				}
				require.Equal(t, receiveTimeoutStatus{0, time.Hour}, status())
				deliver(stale)
				require.Equal(t, receiveTimeoutStatus{1, 0}, status(), "marked traffic must preserve the pending timeout")
				mailbox.Mailbox.PostUserMessage(stale.trigger)
				require.Equal(t, receiveTimeoutStatus{1, 0}, status())
				return
			}
			system.Root.Send(pid, func(ctx Context) {
				switch operation {
				case "cancel":
					ctx.CancelReceiveTimeout()
				case "rearm":
					ctx.CancelReceiveTimeout()
					ctx.SetReceiveTimeout(2 * time.Hour)
				}
				// An ordinary message automatically resets the timeout in all cases
				// where the actor still has a nonzero receive timeout.
			})
			duration := time.Hour
			if operation == "cancel" {
				duration = 0
			} else if operation == "rearm" {
				duration = 2 * time.Hour
			}
			require.Equal(t, receiveTimeoutStatus{0, duration}, status())
			deliver(stale)
			require.Equal(t, receiveTimeoutStatus{0, duration}, status(), "expired callback must not cancel or deliver the new timeout")

			if operation == "cancel" {
				system.Root.Send(pid, func(ctx Context) { ctx.SetReceiveTimeout(time.Hour) })
				require.Equal(t, receiveTimeoutStatus{0, time.Hour}, status())
			}
			current := expire()
			deliver(current)
			require.Equal(t, receiveTimeoutStatus{1, 0}, status(), "current timeout must still be delivered")
			// Replaying a consumed tick must not deliver ReceiveTimeout twice.
			mailbox.Mailbox.PostUserMessage(current.trigger)
			require.Equal(t, receiveTimeoutStatus{1, 0}, status())
		})
	}
}
