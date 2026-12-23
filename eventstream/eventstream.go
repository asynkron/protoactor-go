// Package eventstream implements a simple publish-subscribe event stream.
package eventstream

import (
	"sync"
	"sync/atomic"
)

// Handler defines a callback function that must be passed when subscribing.
type Handler func(interface{})

// Predicate is a function used to filter messages before being forwarded to a subscriber.
type Predicate func(evt interface{}) bool

// EventStream is a threadsafe publish-subscribe message bus.
type EventStream struct {
	sync.RWMutex

	// slice containing our subscriptions
	subscriptions []*Subscription

	// Number of registered subscriptions, protected by RWMutex.
	counter int32
}

// NewEventStream creates and returns an EventStream.
func NewEventStream() *EventStream {
	es := &EventStream{
		subscriptions: []*Subscription{},
	}

	return es
}

// Subscribe attaches the given handler to the EventStream.
func (es *EventStream) Subscribe(handler Handler) *Subscription {
	return es.subscribe(handler, nil)
}

// SubscribeWithPredicate creates a Subscription and sets a predicate to filter messages.
// It returns a pointer to the Subscription.
func (es *EventStream) SubscribeWithPredicate(handler Handler, p Predicate) *Subscription {
	return es.subscribe(handler, p)
}

func (es *EventStream) subscribe(handler Handler, p Predicate) *Subscription {
	sub := &Subscription{
		es:      es,
		handler: handler,
		p:       p,
		active:  1,
	}

	es.Lock()
	defer es.Unlock()

	sub.id = es.counter
	es.counter++
	es.subscriptions = append(es.subscriptions, sub)

	return sub
}

// Unsubscribe removes the subscription, even if it is inactive.
// Callbacks already captured by Publish may still run after Unsubscribe returns.
func (es *EventStream) Unsubscribe(sub *Subscription) {
	if sub == nil || sub.es != es {
		return
	}

	es.Lock()
	defer es.Unlock()

	if sub.id < 0 || int(sub.id) >= len(es.subscriptions) || es.subscriptions[sub.id] != sub {
		return
	}

	sub.Deactivate()
	last := len(es.subscriptions) - 1
	es.subscriptions[sub.id] = es.subscriptions[last]
	es.subscriptions[sub.id].id = sub.id
	es.subscriptions[last] = nil
	es.subscriptions = es.subscriptions[:last]
	sub.id = -1
	es.counter--

	if es.counter == 0 {
		es.subscriptions = nil
	}
}

// Publish synchronously sends the event to a snapshot of active subscribers.
// Predicates and handlers run outside the subscription lock and may reenter the
// stream. Concurrent publishers may invoke the same callback concurrently.
func (es *EventStream) Publish(evt interface{}) {
	subs := make([]*Subscription, 0, es.Length())
	es.RLock()
	for _, sub := range es.subscriptions {
		if sub.IsActive() {
			subs = append(subs, sub)
		}
	}
	es.RUnlock()

	for _, sub := range subs {
		// there is a subscription predicate and it didn't pass, return
		if sub.p != nil && !sub.p(evt) {
			continue
		}

		// finally here, lets execute our handler
		sub.handler(evt)
	}
}

// Length returns the number of subscribers currently in the stream.
func (es *EventStream) Length() int32 {
	es.RLock()
	defer es.RUnlock()
	return es.counter
}

// Subscription represents a registered handler and its state.
//
// It can be passed to Unsubscribe when the observer is no longer interested in receiving messages.
type Subscription struct {
	es      *EventStream
	id      int32
	handler Handler
	p       Predicate
	active  uint32
}

// Activate sets the Subscription as active. It returns true if the state changed.
// It does not register a subscription that has been removed by Unsubscribe.
func (s *Subscription) Activate() bool {
	return atomic.CompareAndSwapUint32(&s.active, 0, 1)
}

// Deactivate pauses delivery without removing the registration. It returns true
// if the state changed. Callbacks already captured by Publish may still run.
func (s *Subscription) Deactivate() bool {
	return atomic.CompareAndSwapUint32(&s.active, 1, 0)
}

// IsActive reports whether the Subscription is active.
func (s *Subscription) IsActive() bool {
	return atomic.LoadUint32(&s.active) == 1
}
