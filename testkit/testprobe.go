package testkit

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// messageAndSender captures a message and its sender.
type messageAndSender struct {
	message interface{}
	sender  *actor.PID
}

// TestProbe is an actor used in tests to intercept and assert on messages.
// It stores every incoming message after initial startup along with its sender.
type TestProbe struct {
	mailbox      chan messageAndSender
	ctx          actor.Context
	sender       *actor.PID
	mu           sync.RWMutex
	mailboxStats *TestMailboxStats
}

// NewTestProbe creates a new TestProbe instance.
func NewTestProbe() *TestProbe {
	return &TestProbe{mailbox: make(chan messageAndSender, 100), mailboxStats: NewTestMailboxStats(nil)}
}

// Props creates props for this probe with mailbox barriers enabled. Spawn it
// once. Ordinary probe reads and sender tracking are independent of barriers.
func (tp *TestProbe) Props() *actor.Props {
	return actor.PropsFromProducer(func() actor.Actor { return tp }, WithMailboxStats(tp.mailboxStats))
}

// Barrier observes completed mailbox entries without consuming probe messages.
// Spawn using Props; see TestMailboxStats.Barrier for interval and timeout rules.
func (tp *TestProbe) Barrier(timeout time.Duration) (MailboxSnapshot, error) {
	return tp.mailboxStats.Barrier(timeout)
}

// ExpectMessages checks both exact mailbox counts within a bounded barrier.
// It includes system traffic that never reaches Receive and preserves unread messages.
func (tp *TestProbe) ExpectMessages(user, system int, timeout time.Duration) error {
	return tp.mailboxStats.ExpectMessages(user, system, timeout)
}

// ExpectEmpty waits for earlier mailbox entries and checks for pending posts.
// It does not check or drain the probe's unread message buffer.
func (tp *TestProbe) ExpectEmpty(timeout time.Duration) error {
	return tp.mailboxStats.ExpectEmpty(timeout)
}

// Receive implements actor.Actor. It records all messages after initialization.
func (tp *TestProbe) Receive(ctx actor.Context) {
	if _, started := ctx.Message().(*actor.Started); started {
		tp.mu.Lock()
		if tp.ctx == nil {
			tp.ctx = ctx
			tp.mu.Unlock()
			return
		}
		tp.mu.Unlock()
	}
	tp.mailbox <- messageAndSender{message: ctx.Message(), sender: ctx.Sender()}
}

// Context returns the probe's context. It panics before the actor receives Started.
func (tp *TestProbe) Context() actor.Context {
	tp.mu.RLock()
	defer tp.mu.RUnlock()
	if tp.ctx == nil {
		panic("probe context is nil")
	}
	return tp.ctx
}

// Sender returns the sender of the last retrieved message.
func (tp *TestProbe) Sender() *actor.PID {
	tp.mu.RLock()
	defer tp.mu.RUnlock()
	return tp.sender
}

func (tp *TestProbe) setSender(sender *actor.PID) {
	tp.mu.Lock()
	tp.sender = sender
	tp.mu.Unlock()
}

// ExpectNoMessage verifies that no message arrives within the allowed time.
func (tp *TestProbe) ExpectNoMessage(timeAllowed time.Duration) error {
	if timeAllowed == 0 {
		timeAllowed = time.Second
	}
	select {
	case m := <-tp.mailbox:
		return fmt.Errorf("waited %v and received message of type %T", timeAllowed, m.message)
	case <-time.After(timeAllowed):
		return nil
	}
}

// GetNextMessage waits for the next message and returns it.
func (tp *TestProbe) GetNextMessage(timeAllowed time.Duration) (interface{}, error) {
	if timeAllowed == 0 {
		timeAllowed = time.Second
	}
	select {
	case m := <-tp.mailbox:
		tp.setSender(m.sender)
		return m.message, nil
	case <-time.After(timeAllowed):
		return nil, fmt.Errorf("waited %v but failed to receive a message", timeAllowed)
	}
}

// Send forwards a message to the target actor.
func (tp *TestProbe) Send(target *actor.PID, message interface{}) { tp.Context().Send(target, message) }

// Request sends a request message from the probe to the target.
func (tp *TestProbe) Request(target *actor.PID, message interface{}) {
	tp.Context().Request(target, message)
}

// Respond sends a response to the last sender if present.
func (tp *TestProbe) Respond(message interface{}) {
	if sender := tp.Sender(); sender != nil {
		tp.Send(sender, message)
	}
}

// Helper functions -------------------------------------------------------

// GetNextMessageOf waits for the next message and asserts its type.
func GetNextMessageOf[T any](tp *TestProbe, timeAllowed time.Duration) (T, error) {
	var zero T
	msg, err := tp.GetNextMessage(timeAllowed)
	if err != nil {
		return zero, err
	}
	typed, ok := msg.(T)
	if !ok {
		return zero, fmt.Errorf("message expected type %T, actual type %T", zero, msg)
	}
	return typed, nil
}

// GetNextMessageWhere waits for the next message of type T matching the predicate.
func GetNextMessageWhere[T any](tp *TestProbe, when func(T) bool, timeAllowed time.Duration) (T, error) {
	msg, err := GetNextMessageOf[T](tp, timeAllowed)
	if err != nil {
		var zero T
		return zero, err
	}
	if !when(msg) {
		var zero T
		return zero, errors.New("condition not met")
	}
	return msg, nil
}

// FishForMessage waits until a message of type T arrives that satisfies when.
func FishForMessage[T any](tp *TestProbe, when func(T) bool, timeAllowed time.Duration) (T, error) {
	var zero T
	if timeAllowed == 0 {
		timeAllowed = time.Second
	}
	deadline := time.Now().Add(timeAllowed)
	for time.Now().Before(deadline) {
		remaining := time.Until(deadline)
		select {
		case m := <-tp.mailbox:
			if typed, ok := m.message.(T); ok && when(typed) {
				tp.setSender(m.sender)
				return typed, nil
			}
		case <-time.After(remaining):
			return zero, errors.New("message not found")
		}
	}
	return zero, errors.New("message not found")
}

// FishForMessageOf waits for any message of type T.
func FishForMessageOf[T any](tp *TestProbe, timeAllowed time.Duration) (T, error) {
	return FishForMessage(tp, func(T) bool { return true }, timeAllowed)
}

// RequestFuture sends a request and waits for a typed response.
func RequestFuture[T any](tp *TestProbe, target *actor.PID, message interface{}, timeout time.Duration) (T, error) {
	var zero T
	res, err := tp.Context().RequestFuture(target, message, timeout).Result()
	if err != nil {
		return zero, err
	}
	typed, ok := res.(T)
	if !ok {
		return zero, fmt.Errorf("message expected type %T, actual type %T", zero, res)
	}
	return typed, nil
}

// implicit PID conversion is not available in Go; use tp.Context().Self() for the probe PID.
