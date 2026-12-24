package actor

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type priorityTestMessage struct {
	priority int8
}

func (m *priorityTestMessage) GetPriority() int8 {
	return m.priority
}

func TestPriorityQueueOrdering(t *testing.T) {
	backends := []struct {
		name     string
		newQueue func() *priorityQueue
	}{
		{"goring", NewPriorityGoringQueue},
		{"mpsc", NewPriorityMpscQueue},
	}
	for _, backend := range backends {
		t.Run(backend.name, func(t *testing.T) {
			for _, mixed := range []bool{false, true} {
				name := "raw"
				if mixed {
					name = "mixed envelopes"
				}
				t.Run(name, func(t *testing.T) {
					fixtures := []struct {
						name    string
						message interface{}
						wrap    bool
					}{
						{"low envelope", &priorityTestMessage{0}, true},
						{"below minimum raw", &priorityTestMessage{-128}, false},
						{"below minimum envelope", &priorityTestMessage{-1}, true},
						{"low raw", &priorityTestMessage{0}, false},
						{"default envelope", "wrapped default", true},
						{"explicit default raw", &priorityTestMessage{4}, false},
						{"default raw", "raw default", false},
						{"explicit default envelope", &priorityTestMessage{4}, true},
						{"high envelope", &priorityTestMessage{7}, true},
						{"above maximum raw", &priorityTestMessage{127}, false},
						{"above maximum envelope", &priorityTestMessage{8}, true},
						{"high raw", &priorityTestMessage{7}, false},
						{"priority five envelope", &priorityTestMessage{5}, true},
						{"priority six raw", &priorityTestMessage{6}, false},
					}
					q := backend.newQueue()
					messages := make([]interface{}, len(fixtures))
					senders := make([]*PID, len(fixtures))
					for i, fixture := range fixtures {
						message := fixture.message
						if mixed && fixture.wrap {
							senders[i] = &PID{Id: fixture.name}
							message = &MessageEnvelope{
								Message: message,
								Sender:  senders[i],
								Header:  messageHeader{"test": fixture.name},
							}
						}
						messages[i] = message
						q.Push(message)
					}

					// Higher priorities first; equal (including clamped and default)
					// priorities retain enqueue order across raw and wrapped messages.
					for _, i := range []int{8, 9, 10, 11, 13, 12, 4, 5, 6, 7, 0, 1, 2, 3} {
						got := q.Pop()
						fixture := fixtures[i]
						if mixed && fixture.wrap {
							require.Same(t, messages[i], got, fixture.name)
							envelope := got.(*MessageEnvelope)
							if _, ok := fixture.message.(*priorityTestMessage); ok {
								require.Same(t, fixture.message, envelope.Message, fixture.name)
							} else {
								require.Equal(t, fixture.message, envelope.Message, fixture.name)
							}
							require.Same(t, senders[i], envelope.Sender, fixture.name)
							require.Equal(t, messageHeader{"test": fixture.name}, envelope.Header, fixture.name)
						} else if _, ok := fixture.message.(*priorityTestMessage); ok {
							require.Same(t, messages[i], got, fixture.name)
						} else {
							require.Equal(t, messages[i], got, fixture.name)
						}
					}
					require.Nil(t, q.Pop())
				})
			}
		})
	}
}
