package testkit

import (
	"errors"
	"fmt"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// MailboxCounts counts completed invocations by queue, including lifecycle and
// mailbox-handled system traffic. Messages are counted once per queue entry;
// a batch follows the mailbox's normal expansion rules.
type MailboxCounts struct {
	// User counts entries processed from the user queue.
	User int
	// System counts entries processed from the prioritized system queue.
	System int
}

// MailboxSnapshot is an immutable observation of a mailbox at a completed
// barrier. Processed counts completions since the previous successful barrier
// (or attachment, for the first barrier). Pending counts ordinary posts whose
// completion callback has not run, across both queues, including an active turn.
// Barrier messages are excluded. This does not describe the probe's unread
// messages, future posts, asynchronous work or messages stashed by an actor.
type MailboxSnapshot struct {
	// Processed counts completed entries in the observation interval.
	Processed MailboxCounts
	// Pending counts ordinary posts without a completion callback.
	Pending int
}

// ExpectUserMessages checks the exact user-message count in this observation.
func (s MailboxSnapshot) ExpectUserMessages(expected int) error {
	if s.Processed.User != expected {
		return fmt.Errorf("user messages: expected %d, actual %d", expected, s.Processed.User)
	}
	return nil
}

// ExpectSystemMessages checks the exact system-message count in this observation.
func (s MailboxSnapshot) ExpectSystemMessages(expected int) error {
	if s.Processed.System != expected {
		return fmt.Errorf("system messages: expected %d, actual %d", expected, s.Processed.System)
	}
	return nil
}

// ExpectEmpty checks that no ordinary post awaited completion at the barrier.
// A later post can make the mailbox nonempty immediately after the observation.
func (s MailboxSnapshot) ExpectEmpty() error {
	if s.Pending != 0 {
		return fmt.Errorf("pending messages: expected 0, actual %d", s.Pending)
	}
	return nil
}

// MailboxEvents contains copies of the collector's event slices. Message values
// themselves are not copied; callers must not mutate shared message contents.
type MailboxEvents struct {
	// Stats records the sequence of all legacy mailbox events.
	Stats []interface{}
	// Posted records original posted entries, retaining envelopes.
	Posted []interface{}
	// Received records entries reported to the receive callback.
	Received []interface{}
}

// Snapshot returns independent copies of the event slices under the collector's
// lock. It does not wait for processing or advance the barrier interval.
func (t *TestMailboxStats) Snapshot() MailboxEvents {
	t.mu.Lock()
	defer t.mu.Unlock()
	return MailboxEvents{
		Stats:    append([]interface{}(nil), t.Stats...),
		Posted:   append([]interface{}(nil), t.Posted...),
		Received: append([]interface{}(nil), t.Received...),
	}
}

type mailboxBarrier struct {
	done      chan struct{}
	deadline  time.Time
	cancelled bool // guarded by the collector's mutex
	completed bool
	snapshot  MailboxSnapshot
}

// Barrier waits at most timeout for earlier user and system queue entries to
// finish. Zero uses one second; a negative duration expires immediately. It
// requires WithMailboxStats. Do not wait from the actor's own Receive method.
//
// The hidden marker uses the user FIFO, so system messages retain priority.
// System messages posted later that overtake the marker belong to this interval;
// later user entries belong to the next one. Concurrent posts have no fixed
// ordering relative to marker placement. The first interval includes Started.
// Concurrent barriers are serialized within the same timeout budget.
//
// A completed barrier advances the interval even if a subsequent count assertion
// fails. A timed-out barrier never advances it, including when its marker later
// runs. On error, the returned snapshot is only a partial observation. A stopped,
// suspended or blocked actor can time out; the wait never resumes or stops it.
func (t *TestMailboxStats) Barrier(timeout time.Duration) (MailboxSnapshot, error) {
	if timeout == 0 {
		timeout = time.Second
	}
	deadline := time.Now().Add(timeout)
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	t.mu.Lock()
	mailbox := t.mailbox
	t.mu.Unlock()
	if mailbox == nil {
		return MailboxSnapshot{}, errors.New("mailbox barrier requires WithMailboxStats")
	}

	select {
	case t.barrierGate <- struct{}{}:
		defer func() { <-t.barrierGate }()
	case <-timer.C:
		return t.barrierTimeout(timeout)
	}
	if !time.Now().Before(deadline) {
		return t.barrierTimeout(timeout)
	}

	barrier := &mailboxBarrier{done: make(chan struct{}), deadline: deadline}
	// A synchronized dispatcher may execute actor code while posting. Keep that
	// execution outside the caller's bounded wait, too. A late marker is inert.
	go mailbox.PostUserMessage(barrier)
	select {
	case <-barrier.done:
	case <-timer.C:
	}
	t.mu.Lock()
	if barrier.completed {
		snapshot := barrier.snapshot
		t.mu.Unlock()
		return snapshot, nil
	}
	barrier.cancelled = true
	t.mu.Unlock()
	return t.barrierTimeout(timeout)
}

func (t *TestMailboxStats) observation() MailboxSnapshot {
	return MailboxSnapshot{
		Processed: MailboxCounts{
			User:   t.processed.User - t.baseline.User,
			System: t.processed.System - t.baseline.System,
		},
		Pending: t.pending,
	}
}

func (t *TestMailboxStats) barrierTimeout(timeout time.Duration) (MailboxSnapshot, error) {
	t.mu.Lock()
	snapshot := t.observation()
	t.mu.Unlock()
	return snapshot, fmt.Errorf("mailbox barrier timed out after %v: actual user %d, system %d, pending %d",
		timeout, snapshot.Processed.User, snapshot.Processed.System, snapshot.Pending)
}

// ExpectMessages places a bounded barrier and checks both exact counts. A
// completed barrier consumes the interval on mismatch, without reading probe
// messages. Timeout errors include expected and partially processed counts.
func (t *TestMailboxStats) ExpectMessages(user, system int, timeout time.Duration) error {
	snapshot, err := t.Barrier(timeout)
	if err != nil {
		return fmt.Errorf("mailbox messages: expected user %d, system %d; %w", user, system, err)
	}
	if snapshot.Processed.User != user || snapshot.Processed.System != system {
		return fmt.Errorf("mailbox messages: expected user %d, system %d; actual user %d, system %d",
			user, system, snapshot.Processed.User, snapshot.Processed.System)
	}
	return nil
}

// ExpectEmpty places a bounded barrier and checks that no ordinary posted entry
// still awaits completion. It advances the observation interval on completion.
func (t *TestMailboxStats) ExpectEmpty(timeout time.Duration) error {
	snapshot, err := t.Barrier(timeout)
	if err != nil {
		return err
	}
	return snapshot.ExpectEmpty()
}

// MessagePostedToMailbox implements actor.MailboxMessageObserver. Counts are
// based on the actual queue, independently of sender and receiver middleware.
func (t *TestMailboxStats) MessagePostedToMailbox(message interface{}, _ bool) {
	if _, ok := message.(*mailboxBarrier); ok {
		return
	}
	t.mu.Lock()
	t.pending++
	t.mu.Unlock()
}

// MessageProcessed implements actor.MailboxMessageObserver. Completion is
// distinct from posting and is reported after mailbox receive callbacks return.
func (t *TestMailboxStats) MessageProcessed(message interface{}, systemMessage bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if barrier, ok := message.(*mailboxBarrier); ok {
		if !barrier.cancelled && time.Now().Before(barrier.deadline) {
			barrier.snapshot = t.observation()
			t.baseline = t.processed
			barrier.completed = true
		}
		close(barrier.done)
		return
	}
	t.pending--
	if systemMessage {
		t.processed.System++
	} else {
		t.processed.User++
	}
}

type testMailbox struct {
	actor.Mailbox
}

func (m *testMailbox) RegisterHandlers(invoker actor.MessageInvoker, dispatcher actor.Dispatcher) {
	m.Mailbox.RegisterHandlers(&barrierInvoker{MessageInvoker: invoker}, dispatcher)
}

type barrierInvoker struct {
	actor.MessageInvoker
}

func (i *barrierInvoker) InvokeUserMessage(message interface{}) {
	if _, ok := message.(*mailboxBarrier); !ok {
		i.MessageInvoker.InvokeUserMessage(message)
	}
}

var _ actor.MailboxMessageObserver = (*TestMailboxStats)(nil)
