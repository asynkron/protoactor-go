package persistence

import (
	"sync"

	"google.golang.org/protobuf/proto"
)

type entry struct {
	eventIndex int // the event index right after snapshot
	snapshot   proto.Message
	eventStart int // absolute index of the first retained event
	events     []proto.Message
}

// InMemoryProvider retains snapshots and events in process memory. Messages must
// be treated as immutable after persistence. It must not be copied after use.
type InMemoryProvider struct {
	snapshotInterval int
	mu               sync.RWMutex // protects the map and every entry's fields
	store            map[string]*entry
}

// NewInMemoryProvider creates an empty store. A non-positive snapshot interval
// disables automatic snapshot requests.
func NewInMemoryProvider(snapshotInterval int) *InMemoryProvider {
	return &InMemoryProvider{
		snapshotInterval: snapshotInterval,
		store:            make(map[string]*entry),
	}
}

// loadOrInit requires the caller to hold provider.mu for writing.
func (provider *InMemoryProvider) loadOrInit(actorName string) *entry {
	stored := provider.store[actorName]
	if stored == nil {
		stored = &entry{}
		provider.store[actorName] = stored
	}
	return stored
}

// Restart is a no-op because in-memory writes complete synchronously.
func (provider *InMemoryProvider) Restart() {}

// GetSnapshotInterval returns the configured automatic snapshot interval.
func (provider *InMemoryProvider) GetSnapshotInterval() int {
	return provider.snapshotInterval
}

// GetSnapshot returns the latest snapshot without creating an entry on a miss.
func (provider *InMemoryProvider) GetSnapshot(actorName string) (snapshot interface{}, eventIndex int, ok bool) {
	provider.mu.RLock()
	defer provider.mu.RUnlock()
	stored := provider.store[actorName]
	if stored == nil || stored.snapshot == nil {
		return nil, 0, false
	}
	return stored.snapshot, stored.eventIndex, true
}

// PersistSnapshot replaces the actor's latest snapshot.
func (provider *InMemoryProvider) PersistSnapshot(actorName string, eventIndex int, snapshot proto.Message) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	stored := provider.loadOrInit(actorName)
	stored.eventIndex = eventIndex
	stored.snapshot = snapshot
}

// DeleteSnapshots releases the latest snapshot if its index is at most inclusiveToIndex.
func (provider *InMemoryProvider) DeleteSnapshots(actorName string, inclusiveToIndex int) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	if stored := provider.store[actorName]; stored != nil && stored.eventIndex <= inclusiveToIndex {
		stored.snapshot = nil
		stored.eventIndex = 0
	}
}

// GetEvents replays a stable view of [eventIndexStart, eventIndexEnd), with zero
// end meaning all retained events. Callbacks run without holding provider locks.
func (provider *InMemoryProvider) GetEvents(actorName string, eventIndexStart int, eventIndexEnd int, callback func(event interface{})) {
	provider.mu.RLock()
	stored := provider.store[actorName]
	if stored == nil {
		provider.mu.RUnlock()
		return
	}
	start := max(eventIndexStart-stored.eventStart, 0)
	end := len(stored.events)
	if eventIndexEnd != 0 {
		end = min(eventIndexEnd-stored.eventStart, end)
	}
	if start >= end {
		provider.mu.RUnlock()
		return
	}
	events := append([]proto.Message(nil), stored.events[start:end]...)
	provider.mu.RUnlock()
	for _, event := range events {
		callback(event)
	}
}

// PersistEvent appends an event. As before, callers supply consecutive indices
// starting at zero; events are retained in append order.
func (provider *InMemoryProvider) PersistEvent(actorName string, _ int, event proto.Message) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	stored := provider.loadOrInit(actorName)
	stored.events = append(stored.events, event)
}

// DeleteEvents releases events through inclusiveToIndex without renumbering survivors.
func (provider *InMemoryProvider) DeleteEvents(actorName string, inclusiveToIndex int) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	stored := provider.store[actorName]
	if stored == nil || inclusiveToIndex < stored.eventStart {
		return
	}
	count := len(stored.events)
	if inclusiveToIndex-stored.eventStart < count {
		count = inclusiveToIndex - stored.eventStart + 1
	}
	// Copy survivors so deleted payloads and the old backing array can be collected.
	stored.events = append([]proto.Message(nil), stored.events[count:]...)
	stored.eventStart += count
}
