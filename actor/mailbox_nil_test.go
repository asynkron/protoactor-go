package actor

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type nilPayloadRecorder struct {
	mailboxObserver
	messages     []interface{}
	legacyPosted []interface{}
}

func (r *nilPayloadRecorder) InvokeUserMessage(message interface{}) {
	r.messages = append(r.messages, message)
}

func (*nilPayloadRecorder) InvokeSystemMessage(interface{}) {
	panic("unexpected system message")
}

func (*nilPayloadRecorder) EscalateFailure(reason interface{}, _ interface{}) { panic(reason) }

func (r *nilPayloadRecorder) MessagePosted(message interface{}) {
	r.legacyPosted = append(r.legacyPosted, message)
}

// TestMailboxNilPayloadProgress checks delivery and draining through the real
// scheduler, queues and observer callbacks, including recursively expanded nils.
func TestMailboxNilPayloadProgress(t *testing.T) {
	for _, backend := range []struct {
		name     string
		producer func(...MailboxMiddleware) MailboxProducer
	}{
		{"unbounded", Unbounded},
		{"lockfree", UnboundedLockfree},
		{"priority", UnboundedPriority},
		{"priority-mpsc", UnboundedPriorityMpsc},
		{"bounded", func(m ...MailboxMiddleware) MailboxProducer { return Bounded(32, m...) }},
		{"dropping", func(m ...MailboxMiddleware) MailboxProducer { return BoundedDropping(32, m...) }},
	} {
		t.Run(backend.name, func(t *testing.T) {
			recorder := &nilPayloadRecorder{}
			dispatcher := &parityDispatcher{}
			mailbox := backend.producer(recorder)()
			mailbox.RegisterHandlers(recorder, dispatcher)
			batch := &dummyMessageBatch{messages: []interface{}{nil, "batch child"}}
			wrappedBatch := &MessageEnvelope{Message: batch, Sender: NewPID("local", "batch-sender"), Header: messageHeader{"key": "batch"}}
			nilEnvelope := &MessageEnvelope{Sender: NewPID("local", "sender"), Header: messageHeader{"key": "value"}}
			for _, message := range []interface{}{nil, "after nil", batch, wrappedBatch, nilEnvelope, "last"} {
				mailbox.PostUserMessage(message)
			}
			want := []interface{}{nil, "after nil", nil, "batch child", batch, nil, "batch child", wrappedBatch, nilEnvelope, "last"}
			require.Equal(t, len(want), mailbox.UserMessageCount())
			dispatcher.drain(t)
			require.Equal(t, want, recorder.messages)
			require.Zero(t, mailbox.UserMessageCount())
			require.Equal(t, want, recorder.legacyPosted)
			require.Equal(t, want, recorder.received)
			var events []mailboxQueueEvent
			for _, message := range want {
				events = append(events, mailboxQueueEvent{message: message})
			}
			require.Equal(t, events, recorder.posted)
			require.Equal(t, events, recorder.processed)
			require.Same(t, wrappedBatch, recorder.messages[7])
			require.Same(t, nilEnvelope, recorder.messages[8])
			require.Equal(t, "batch", wrappedBatch.GetHeader("key"))
			require.Equal(t, "value", nilEnvelope.GetHeader("key"))

			// A later post must schedule and complete after the mailbox drained.
			mailbox.PostUserMessage("later")
			dispatcher.drain(t)
			require.Equal(t, append(want, "later"), recorder.messages)
			require.Zero(t, mailbox.UserMessageCount())
		})
	}
}
