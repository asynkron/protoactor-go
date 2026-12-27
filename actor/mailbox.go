package actor

import (
	"runtime"
	"sync/atomic"

	"github.com/asynkron/protoactor-go/internal/queue/mpsc"
)

// MailboxMiddleware is an interface for intercepting messages and events in the mailbox
type MailboxMiddleware interface {
	MailboxStarted()
	MessagePosted(message interface{})
	MessageReceived(message interface{})
	MailboxEmpty()
}

// MailboxMessageObserver optionally extends MailboxMiddleware with queue-aware
// events from the default mailbox. systemMessage identifies the queue used,
// regardless of the message's Go type. Posting happens before enqueueing;
// processing is reported after the invocation and MessageReceived callbacks
// return, including mailbox-handled suspend and resume messages. An invocation
// that panics does not produce a processing event.
type MailboxMessageObserver interface {
	// MessagePostedToMailbox reports the selected queue before enqueueing.
	MessagePostedToMailbox(message interface{}, systemMessage bool)
	// MessageProcessed reports completion after legacy receive callbacks.
	MessageProcessed(message interface{}, systemMessage bool)
}

// MessageInvoker is the interface used by a mailbox to forward messages for processing
type MessageInvoker interface {
	InvokeSystemMessage(interface{})
	InvokeUserMessage(interface{})
	EscalateFailure(reason interface{}, message interface{})
}

// Mailbox interface is used to enqueue messages to the mailbox
type Mailbox interface {
	// PostUserMessage enqueues a user payload. Default mailboxes accept nil.
	PostUserMessage(message interface{})
	PostSystemMessage(message interface{})
	RegisterHandlers(invoker MessageInvoker, dispatcher Dispatcher)
	Start()
	UserMessageCount() int
}

// MailboxProducer is a function which creates a new mailbox
type MailboxProducer func() Mailbox

const (
	idle int32 = iota
	running
)

const maxMessageBatchDepth = 32

// nilUserMessage distinguishes a nil payload from a queue's empty sentinel.
// It never escapes the mailbox through invocation or middleware callbacks.
type nilUserMessage struct{}

type droppingQueue interface {
	PushDropping(interface{}) bool
}

type defaultMailbox struct {
	userMailbox     queue
	droppingMailbox droppingQueue
	systemMailbox   *mpsc.Queue
	schedulerStatus int32
	userMessages    int32
	sysMessages     int32
	suspended       int32
	invoker         MessageInvoker
	dispatcher      Dispatcher
	middlewares     []MailboxMiddleware
}

func (m *defaultMailbox) PostUserMessage(message interface{}) {
	m.postUserMessage(message, 0)
}

func (m *defaultMailbox) postUserMessage(message interface{}, depth int) {
	if depth < maxMessageBatchDepth {
		// is it a raw batch message?
		if batch, ok := message.(MessageBatch); ok {
			messages := batch.GetMessages()

			for _, msg := range messages {
				m.postUserMessage(msg, depth+1)
			}
		}

		if env, ok := message.(*MessageEnvelope); ok {
			if batch, ok := env.Message.(MessageBatch); ok {
				messages := batch.GetMessages()

				for _, msg := range messages {
					m.postUserMessage(msg, depth+1)
				}
			}
		}
	}

	// normal messages
	m.notifyPosted(message, false)
	if message == nil {
		message = nilUserMessage{}
	}
	if m.droppingMailbox != nil {
		if !m.droppingMailbox.PushDropping(message) {
			atomic.AddInt32(&m.userMessages, 1)
		}
	} else {
		m.userMailbox.Push(message)
		atomic.AddInt32(&m.userMessages, 1)
	}
	m.schedule()
}

func (m *defaultMailbox) PostSystemMessage(message interface{}) {
	m.notifyPosted(message, true)
	m.systemMailbox.Push(message)
	atomic.AddInt32(&m.sysMessages, 1)
	m.schedule()
}

func (m *defaultMailbox) notifyPosted(message interface{}, systemMessage bool) {
	for _, middleware := range m.middlewares {
		middleware.MessagePosted(message)
		if observer, ok := middleware.(MailboxMessageObserver); ok {
			observer.MessagePostedToMailbox(message, systemMessage)
		}
	}
}

func (m *defaultMailbox) notifyProcessed(message interface{}, systemMessage bool) {
	for _, middleware := range m.middlewares {
		middleware.MessageReceived(message)
	}
	for _, middleware := range m.middlewares {
		if observer, ok := middleware.(MailboxMessageObserver); ok {
			observer.MessageProcessed(message, systemMessage)
		}
	}
}

func (m *defaultMailbox) RegisterHandlers(invoker MessageInvoker, dispatcher Dispatcher) {
	m.invoker = invoker
	m.dispatcher = dispatcher
}

func (m *defaultMailbox) schedule() {
	if atomic.CompareAndSwapInt32(&m.schedulerStatus, idle, running) {
		m.dispatcher.Schedule(m.processMessages)
	}
}

func (m *defaultMailbox) processMessages() {
process:
	m.run()

	// set mailbox to idle
	atomic.StoreInt32(&m.schedulerStatus, idle)
	sys := atomic.LoadInt32(&m.sysMessages)
	user := atomic.LoadInt32(&m.userMessages)
	// check if there are still messages to process (sent after the message loop ended)
	if sys > 0 || (atomic.LoadInt32(&m.suspended) == 0 && user > 0) {
		// try setting the mailbox back to running
		if atomic.CompareAndSwapInt32(&m.schedulerStatus, idle, running) {
			//	fmt.Printf("looping %v %v %v\n", sys, user, m.suspended)
			goto process
		}
	}

	if user == 0 && (atomic.LoadInt32(&m.suspended) == 0) {
		for _, ms := range m.middlewares {
			ms.MailboxEmpty()
		}
	}
}

func (m *defaultMailbox) run() {
	var msg interface{}

	defer func() {
		if r := recover(); r != nil {
			m.invoker.EscalateFailure(r, msg)
		}
	}()

	processed, throughput := 0, m.dispatcher.Throughput()
	for {
		if processed > throughput {
			processed = 0
			runtime.Gosched()
		}

		processed++

		// keep processing system messages until queue is empty
		if msg = m.systemMailbox.Pop(); msg != nil {
			atomic.AddInt32(&m.sysMessages, -1)
			switch msg.(type) {
			case *SuspendMailbox:
				atomic.StoreInt32(&m.suspended, 1)
			case *ResumeMailbox:
				atomic.StoreInt32(&m.suspended, 0)
			default:
				m.invoker.InvokeSystemMessage(msg)
			}
			m.notifyProcessed(msg, true)
			continue
		}

		// didn't process a system message, so break until we are resumed
		if atomic.LoadInt32(&m.suspended) == 1 {
			return
		}

		if msg = m.userMailbox.Pop(); msg != nil {
			atomic.AddInt32(&m.userMessages, -1)
			if _, ok := msg.(nilUserMessage); ok {
				msg = nil
			}
			m.invoker.InvokeUserMessage(msg)
			m.notifyProcessed(msg, false)
		} else {
			return
		}
	}
}

func (m *defaultMailbox) Start() {
	for _, ms := range m.middlewares {
		ms.MailboxStarted()
	}
}

func (m *defaultMailbox) UserMessageCount() int {
	return int(atomic.LoadInt32(&m.userMessages))
}
