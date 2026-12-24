package actor

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type mailboxQueueEvent struct {
	message interface{}
	system  bool
}

type mailboxObserver struct {
	posted    []mailboxQueueEvent
	processed []mailboxQueueEvent
	received  []interface{}
}

func (*mailboxObserver) MailboxStarted()           {}
func (*mailboxObserver) MailboxEmpty()             {}
func (*mailboxObserver) MessagePosted(interface{}) {}
func (o *mailboxObserver) MessageReceived(message interface{}) {
	o.received = append(o.received, message)
}

func (o *mailboxObserver) MessagePostedToMailbox(message interface{}, systemMessage bool) {
	o.posted = append(o.posted, mailboxQueueEvent{message: message, system: systemMessage})
}

func (o *mailboxObserver) MessageProcessed(message interface{}, systemMessage bool) {
	// All legacy receive callbacks must already have run for this entry.
	if len(o.received) != len(o.processed)+1 {
		panic("processing notification preceded receive callbacks")
	}
	o.processed = append(o.processed, mailboxQueueEvent{message: message, system: systemMessage})
}

func TestMailboxObserverReportsActualQueueAfterProcessing(t *testing.T) {
	observer := &mailboxObserver{}
	invoker := &recordingInvoker{}
	mailbox := Unbounded(observer)()
	mailbox.RegisterHandlers(invoker, NewSynchronizedDispatcher(300))
	suspend := &SuspendMailbox{}
	resume := &ResumeMailbox{}
	mailbox.PostSystemMessage(suspend)
	mailbox.PostUserMessage(1)
	mailbox.PostSystemMessage(2)
	require.Equal(t, []int{2}, invoker.messages)
	require.Equal(t, []mailboxQueueEvent{{message: suspend, system: true}, {message: 2, system: true}}, observer.processed)
	mailbox.PostSystemMessage(resume)
	require.Equal(t, []int{2, 1}, invoker.messages)
	require.Equal(t, []mailboxQueueEvent{
		{message: suspend, system: true},
		{message: 1, system: false},
		{message: 2, system: true},
		{message: resume, system: true},
	}, observer.posted)
	require.Equal(t, []mailboxQueueEvent{
		{message: suspend, system: true},
		{message: 2, system: true},
		{message: resume, system: true},
		{message: 1, system: false},
	}, observer.processed)
}
