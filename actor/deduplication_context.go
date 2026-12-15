package actor

import (
	"container/list"
	"log/slog"
	"time"
)

// Deduplicator extracts a deduplication key from a message.
// Messages yielding the same key within the TTL are treated as duplicates.
type Deduplicator func(interface{}) string

// DeduplicationContext returns a context decorator that ignores duplicate messages
// as determined by the provided Deduplicator function. Keys expire after the
// given TTL, allowing messages to be processed again once the entry is purged.
func DeduplicationContext(fn Deduplicator, ttl time.Duration) ContextDecorator {
	return func(next ContextDecoratorFunc) ContextDecoratorFunc {
		return func(ctx Context) Context {
			return &dedupContext{
				Context: next(ctx),
				dedup:   fn,
				ttl:     ttl,
				seen:    make(map[string]*list.Element),
				order:   list.New(),
			}
		}
	}
}

type dedupEntry struct {
	key      string
	lastSeen time.Time
}

type dedupContext struct {
	Context
	dedup Deduplicator
	ttl   time.Duration
	seen  map[string]*list.Element
	order *list.List
}

// Receive intercepts incoming messages and drops duplicates. The entry
// timestamp is refreshed on each reception and purged when older than the TTL.
func (d *dedupContext) Receive(envelope *MessageEnvelope) {
	now := time.Now()
	d.cleanup(now)

	key := d.dedup(envelope.Message)
	if key != "" {
		if elem, exists := d.seen[key]; exists {
			entry := elem.Value.(*dedupEntry)
			if now.Sub(entry.lastSeen) < d.ttl {
				entry.lastSeen = now
				d.order.MoveToBack(elem)
				d.Logger().Info("Request de-duplicated", slog.String("key", key))
				return
			}
			entry.lastSeen = now
			d.order.MoveToBack(elem)
		} else {
			elem := d.order.PushBack(&dedupEntry{key: key, lastSeen: now})
			d.seen[key] = elem
		}
	}

	d.Context.Receive(envelope)
}

func (d *dedupContext) cleanup(now time.Time) {
	for {
		front := d.order.Front()
		if front == nil {
			return
		}
		entry := front.Value.(*dedupEntry)
		if now.Sub(entry.lastSeen) < d.ttl {
			return
		}
		d.order.Remove(front)
		delete(d.seen, entry.key)
	}
}
