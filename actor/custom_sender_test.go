package actor

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequest_Delivery(t *testing.T) {
	for _, dispatch := range []string{"root custom sender", "actor custom sender", "actor self"} {
		for _, test := range []struct {
			name       string
			wrapped    bool
			middleware bool
			nilSender  bool
		}{
			{name: "raw"},
			{name: "envelope", wrapped: true},
			{name: "middleware", wrapped: true, middleware: true},
			{name: "nil sender", wrapped: true, nilSender: true},
		} {
			if dispatch == "actor self" && test.nilSender {
				continue // Request always uses the requesting actor as sender.
			}
			t.Run(dispatch+"/"+test.name, func(t *testing.T) {
				sys := NewActorSystem()
				defer sys.Shutdown()
				payload := &EchoResponse{}
				originalSender := NewPID(sys.Address(), "original-sender")
				original := &MessageEnvelope{Message: payload, Sender: originalSender}
				original.SetHeader("request-id", "42")
				var message interface{} = payload
				if test.wrapped {
					message = original
				}

				type observation struct {
					message interface{}
					sender  *PID
					headers map[string]string
				}
				delivered := make(chan observation, 1)
				receiver := sys.Root.Spawn(PropsFromFunc(func(ctx Context) {
					switch ctx.Message().(type) {
					case *Started, *Stopping, *Stopped:
						return
					}
					delivered <- observation{ctx.Message(), ctx.Sender(), ctx.MessageHeader().ToMap()}
					if ctx.Sender() != nil {
						ctx.Respond(ctx.Message())
					}
				}))
				defer func() { _ = sys.Root.StopFuture(receiver).Wait() }()
				var sender *PID
				var reply Future
				if !test.nilSender {
					reply = NewFuture(sys, testTimeout)
					sender = reply.PID()
				}
				expectedSender := sender

				intercepted := make(chan observation, 1)
				middleware := func(next SenderFunc) SenderFunc {
					return func(ctx SenderContext, target *PID, envelope *MessageEnvelope) {
						intercepted <- observation{envelope.Message, envelope.Sender, envelope.Header.ToMap()}
						envelope.SetHeader("request-id", "middleware")
						next(ctx, target, envelope)
					}
				}
				if dispatch == "root custom sender" {
					root := sys.Root.Copy()
					if test.middleware {
						root.WithSenderMiddleware(middleware)
					}
					root.RequestWithCustomSender(receiver, message, sender)
				} else {
					props := PropsFromFunc(func(ctx Context) {
						if ctx.Message() == "dispatch" {
							if dispatch == "actor self" {
								ctx.Request(receiver, message)
								return
							}
							ctx.RequestWithCustomSender(receiver, message, sender)
						} else if dispatch == "actor self" && ctx.Message() == payload {
							// Complete only after Respond reaches the requesting actor.
							sys.Root.Send(reply.PID(), ctx.Message())
						}
					})
					if test.middleware {
						props = props.Configure(WithSenderMiddleware(middleware))
					}
					requester := sys.Root.Spawn(props)
					defer func() { _ = sys.Root.StopFuture(requester).Wait() }()
					if dispatch == "actor self" {
						expectedSender = requester
					}
					sys.Root.Send(requester, "dispatch")
				}

				// The deadline bounds a hung test; delivery is synchronized by the channel.
				var received observation
				select {
				case received = <-delivered:
				case <-time.After(testTimeout):
					t.Fatal("request was not delivered")
				}
				assert.Same(t, payload, received.message)
				assert.Same(t, expectedSender, received.sender)
				expectedHeaders := map[string]string{}
				if test.wrapped {
					expectedHeaders["request-id"] = "42"
				}
				if test.middleware {
					var observed observation
					select {
					case observed = <-intercepted: // Middleware runs before receiver delivery.
					default:
						t.Fatal("sender middleware did not observe the request")
					}
					assert.Same(t, payload, observed.message)
					assert.Same(t, expectedSender, observed.sender)
					assert.Equal(t, expectedHeaders, observed.headers)
					expectedHeaders["request-id"] = "middleware"
				}
				assert.Equal(t, expectedHeaders, received.headers)
				if reply != nil {
					result, err := reply.Result()
					require.NoError(t, err)
					assert.Same(t, payload, result, "Respond must reach the request sender")
				}
				assert.Same(t, payload, original.Message)
				assert.Same(t, originalSender, original.Sender)
				assert.Equal(t, messageHeader{"request-id": "42"}, original.Header)
			})
		}
	}
}
