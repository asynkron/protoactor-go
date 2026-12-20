package actor

import (
	"log/slog"
	"sync"

	rbqueue "github.com/Workiva/go-datastructures/queue"
	"github.com/asynkron/protoactor-go/internal/queue/mpsc"
)

type boundedMailboxQueue struct {
	mu          sync.Mutex
	userMailbox *rbqueue.RingBuffer
	dropping    bool
}

func (q *boundedMailboxQueue) Push(m interface{}) {
	_ = q.PushDropping(m)
}

// PushDropping enqueues m and reports whether an older message was dropped to make room.
func (q *boundedMailboxQueue) PushDropping(m interface{}) bool {
	if q.dropping {
		q.mu.Lock()
		defer q.mu.Unlock()

		dropped := false
		limit := q.userMailbox.Cap()
		if limit > 1 {
			limit--
		}
		if q.userMailbox.Len() > 0 && q.userMailbox.Len() >= limit {
			if _, err := q.userMailbox.Get(); err != nil {
				slog.Default().Error("bounded mailbox failed to drop message", slog.Any("error", err))
			} else {
				dropped = true
			}
		}

		if err := q.userMailbox.Put(m); err != nil {
			slog.Default().Error("bounded mailbox failed to enqueue message", slog.Any("error", err))
		}
		return dropped
	}

	if err := q.userMailbox.Put(m); err != nil {
		slog.Default().Error("bounded mailbox failed to enqueue message", slog.Any("error", err))
	}
	return false
}

func (q *boundedMailboxQueue) Pop() interface{} {
	if q.dropping {
		q.mu.Lock()
		defer q.mu.Unlock()
	}

	if q.userMailbox.Len() > 0 {
		m, err := q.userMailbox.Get()
		if err != nil {
			slog.Default().Error("bounded mailbox failed to dequeue message", slog.Any("error", err))
			return nil
		}

		return m
	}

	return nil
}

// Bounded returns a producer which creates a bounded mailbox of the specified size.
func Bounded(size int, mailboxStats ...MailboxMiddleware) MailboxProducer {
	return bounded(size, false, mailboxStats...)
}

// BoundedDropping returns a producer which creates a bounded mailbox of the specified size that drops front element on push.
func BoundedDropping(size int, mailboxStats ...MailboxMiddleware) MailboxProducer {
	return bounded(size, true, mailboxStats...)
}

func bounded(size int, dropping bool, mailboxStats ...MailboxMiddleware) MailboxProducer {
	if size < 1 {
		size = 1
	}

	return func() Mailbox {
		rb := rbqueue.NewRingBuffer(uint64(size))
		q := &boundedMailboxQueue{
			userMailbox: rb,
			dropping:    dropping,
		}

		mb := &defaultMailbox{
			systemMailbox: mpsc.New(),
			userMailbox:   q,
			middlewares:   mailboxStats,
		}
		if dropping {
			mb.droppingMailbox = q
		}
		return mb
	}
}
