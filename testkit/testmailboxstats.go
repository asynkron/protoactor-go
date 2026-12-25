package testkit

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

// TestMailboxStats collects mailbox events for tests. Use WithMailboxStats on
// exactly one actor to enable Barrier and the bounded assertions. Use Snapshot
// to read event slices concurrently; direct access requires external exclusion
// of callbacks. Do not copy a collector after first use.
type TestMailboxStats struct {
	waitForReceived func(interface{}) bool
	// Reset is signaled, without blocking, when the receive predicate matches.
	// Notifications coalesce until consumed; this is not a broadcast event.
	// With mailbox middleware, invocation has returned before the signal, but
	// later middleware callbacks and queue-aware completion may still be pending.
	Reset chan struct{}
	// Stats records start, post, receive and empty events in callback order.
	Stats []interface{}
	// Posted records posted messages, including envelopes and system traffic.
	Posted []interface{}
	// Received records completed messages when used as mailbox middleware.
	Received []interface{}

	mu          sync.Mutex
	mailbox     actor.Mailbox
	barrierGate chan struct{}
	processed   MailboxCounts
	baseline    MailboxCounts
	pending     int
}

// NewTestMailboxStats creates a new stats collector.
func NewTestMailboxStats(wait func(interface{}) bool) *TestMailboxStats {
	return &TestMailboxStats{
		waitForReceived: wait,
		Reset:           make(chan struct{}, 1),
		barrierGate:     make(chan struct{}, 1),
	}
}

// MailboxStarted records the start event.
func (t *TestMailboxStats) MailboxStarted() {
	t.mu.Lock()
	t.Stats = append(t.Stats, "Started")
	t.mu.Unlock()
}

// MessagePosted records a posted message.
func (t *TestMailboxStats) MessagePosted(message interface{}) {
	if _, ok := message.(*mailboxBarrier); ok {
		return
	}
	t.mu.Lock()
	t.Stats = append(t.Stats, message)
	t.Posted = append(t.Posted, message)
	t.mu.Unlock()
}

// MessageReceived records a received message and signals if predicate matches.
func (t *TestMailboxStats) MessageReceived(message interface{}) {
	if _, ok := message.(*mailboxBarrier); ok {
		return
	}
	t.mu.Lock()
	t.Stats = append(t.Stats, message)
	t.Received = append(t.Received, message)
	t.mu.Unlock()
	if t.waitForReceived != nil && t.waitForReceived(message) {
		select {
		case t.Reset <- struct{}{}:
		default:
		}
	}
}

// MailboxEmpty records an empty mailbox event.
func (t *TestMailboxStats) MailboxEmpty() {
	t.mu.Lock()
	t.Stats = append(t.Stats, "Empty")
	t.mu.Unlock()
}

var _ actor.MailboxMiddleware = (*TestMailboxStats)(nil)

// ReceiverMiddleware converts the stats collector into a receiver middleware.
// Every received message is recorded before being passed on.
func (t *TestMailboxStats) ReceiverMiddleware() actor.ReceiverMiddleware {
	return func(next actor.ReceiverFunc) actor.ReceiverFunc {
		return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
			if envelope != nil {
				t.MessageReceived(envelope.Message)
			}
			next(ctx, envelope)
		}
	}
}

// SenderMiddleware converts the stats collector into a sender middleware.
// Each sent message is recorded before being forwarded.
func (t *TestMailboxStats) SenderMiddleware() actor.SenderMiddleware {
	return func(next actor.SenderFunc) actor.SenderFunc {
		return func(ctx actor.SenderContext, target *actor.PID, env *actor.MessageEnvelope) {
			if env != nil {
				t.MessagePosted(env.Message)
			}
			next(ctx, target, env)
		}
	}
}

// WithMailboxStats configures one actor with an unbounded FIFO user mailbox,
// prioritized system messages and a barrier-capable stats collector. The same
// collector must not be shared by actors or reused for another spawn.
func WithMailboxStats(stats *TestMailboxStats) actor.PropsOption {
	return actor.WithMailbox(func() actor.Mailbox {
		mailbox := &testMailbox{Mailbox: actor.Unbounded(stats)()}
		stats.mu.Lock()
		defer stats.mu.Unlock()
		if stats.mailbox != nil {
			panic("testkit: mailbox stats already attached to an actor")
		}
		if stats.barrierGate == nil {
			stats.barrierGate = make(chan struct{}, 1)
		}
		stats.mailbox = mailbox
		return mailbox
	})
}

// WithReceiveStats applies the stats collector as a receive middleware.
func WithReceiveStats(stats *TestMailboxStats) actor.PropsOption {
	return actor.WithReceiverMiddleware(stats.ReceiverMiddleware())
}

// WithSendStats applies the stats collector as a send middleware.
func WithSendStats(stats *TestMailboxStats) actor.PropsOption {
	return actor.WithSenderMiddleware(stats.SenderMiddleware())
}
