package actor

import (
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
				seen:    make(map[string]*dedupEntry),
			}
		}
	}
}

type dedupEntry struct {
	key      string
	lastSeen time.Time
	prev     *dedupEntry
	next     *dedupEntry
}

type dedupContext struct {
	Context
	dedup Deduplicator
	ttl   time.Duration
	seen  map[string]*dedupEntry
	head  *dedupEntry
	tail  *dedupEntry
}

// Receive intercepts incoming messages and drops duplicates. The entry
// timestamp is refreshed on each reception and purged when older than the TTL.
func (d *dedupContext) Receive(envelope *MessageEnvelope) {
	now := time.Now()
	d.cleanup(now)

	key := d.dedup(envelope.Message)
	if key != "" {
		if entry, exists := d.seen[key]; exists {
			if now.Sub(entry.lastSeen) < d.ttl {
				entry.lastSeen = now
				d.moveToBack(entry)
				d.Logger().Info("Request de-duplicated", slog.String("key", key))
				return
			}
			entry.lastSeen = now
			d.moveToBack(entry)
		} else {
			entry := &dedupEntry{key: key, lastSeen: now}
			d.pushBack(entry)
			d.seen[key] = entry
		}
	}

	d.Context.Receive(envelope)
}

func (d *dedupContext) cleanup(now time.Time) {
	for d.head != nil {
		entry := d.head
		if now.Sub(entry.lastSeen) < d.ttl {
			return
		}
		d.remove(entry)
		delete(d.seen, entry.key)
	}
}

func (d *dedupContext) pushBack(entry *dedupEntry) {
	entry.prev = d.tail
	entry.next = nil
	if d.tail != nil {
		d.tail.next = entry
	} else {
		d.head = entry
	}
	d.tail = entry
}

func (d *dedupContext) remove(entry *dedupEntry) {
	if entry.prev != nil {
		entry.prev.next = entry.next
	} else {
		d.head = entry.next
	}
	if entry.next != nil {
		entry.next.prev = entry.prev
	} else {
		d.tail = entry.prev
	}
	entry.prev = nil
	entry.next = nil
}

func (d *dedupContext) moveToBack(entry *dedupEntry) {
	if entry == d.tail {
		return
	}
	d.remove(entry)
	d.pushBack(entry)
}
