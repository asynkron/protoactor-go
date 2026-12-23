package actor

import (
	"sync"
	"testing"

	rbqueue "github.com/Workiva/go-datastructures/queue"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingInvoker struct {
	messages []int
}

func (i *recordingInvoker) InvokeSystemMessage(message interface{}) {
	i.messages = append(i.messages, message.(int))
}

func (i *recordingInvoker) InvokeUserMessage(message interface{}) {
	i.messages = append(i.messages, message.(int))
}

func (*recordingInvoker) EscalateFailure(reason interface{}, _ interface{}) {
	panic(reason)
}

// joiningDispatcher lets the test inspect delivery after all scheduled work exits.
type joiningDispatcher struct {
	sync.WaitGroup
}

func (d *joiningDispatcher) Schedule(fn func()) {
	d.Add(1)
	go func() {
		defer d.Done()
		fn()
	}()
}

func (*joiningDispatcher) Throughput() int { return 300 }

func TestUnboundedLockfreeMailboxConsistency(t *testing.T) {
	for _, systemMessages := range []bool{false, true} {
		name := "user"
		if systemMessages {
			name = "system"
		}
		t.Run(name, func(t *testing.T) {
			const producers, messagesPerProducer = 100, 100
			invoker := &recordingInvoker{}
			dispatcher := &joiningDispatcher{}
			mailbox := UnboundedLockfree()()
			mailbox.RegisterHandlers(invoker, dispatcher)
			var senders sync.WaitGroup
			start := make(chan struct{})
			for producer := 0; producer < producers; producer++ {
				senders.Add(1)
				go func(producer int) {
					defer senders.Done()
					<-start
					for i := 0; i < messagesPerProducer; i++ {
						message := producer*messagesPerProducer + i
						if systemMessages {
							mailbox.PostSystemMessage(message)
						} else {
							mailbox.PostUserMessage(message)
						}
					}
				}(producer)
			}
			close(start)
			senders.Wait()
			// No producer can Schedule after this point. Join the consumers too.
			dispatcher.Wait()
			require.Len(t, invoker.messages, producers*messagesPerProducer)
			next := make([]int, producers)
			for _, message := range invoker.messages {
				require.GreaterOrEqual(t, message, 0)
				require.Less(t, message, producers*messagesPerProducer)
				producer := message / messagesPerProducer
				require.Equal(t, next[producer], message%messagesPerProducer, "producer %d lost, duplicated or reordered a message", producer)
				next[producer]++
			}
			assert.Zero(t, mailbox.UserMessageCount())
		})
	}
}

func TestBoundedMailbox(t *testing.T) {
	size := 3
	mailbox := boundedMailboxQueue{
		userMailbox: rbqueue.NewRingBuffer(uint64(size)),
		dropping:    false,
	}
	mailbox.Push("1")
	mailbox.Push("2")
	mailbox.Push("3")
	assert.Equal(t, "1", mailbox.Pop())
}

func TestBoundedDroppingMailbox(t *testing.T) {
	size := 3
	mailbox := boundedMailboxQueue{
		userMailbox: rbqueue.NewRingBuffer(uint64(size)),
		dropping:    true,
	}
	mailbox.Push("1")
	mailbox.Push("2")
	mailbox.Push("3")
	mailbox.Push("4")
	assert.Equal(t, "2", mailbox.Pop())
}

func TestMailboxUserMessageCount(t *testing.T) {
	const messages = 10
	invoker := &recordingInvoker{}
	mailbox := UnboundedLockfree()()
	mailbox.RegisterHandlers(invoker, NewSynchronizedDispatcher(300))
	mailbox.PostSystemMessage(suspendMailboxMessage)
	for i := 0; i < messages; i++ {
		mailbox.PostUserMessage(i)
	}
	assert.Equal(t, messages, mailbox.UserMessageCount())
	assert.Empty(t, invoker.messages)
	mailbox.PostSystemMessage(resumeMailboxMessage)
	assert.Zero(t, mailbox.UserMessageCount())
	assert.Equal(t, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, invoker.messages)
}
