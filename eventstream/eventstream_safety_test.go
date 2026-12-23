package eventstream_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/stretchr/testify/assert"
)

func TestEventStream_UnsubscribeDoubleAndCrossStreamDoesNotCorrupt(t *testing.T) {
	es1 := eventstream.NewEventStream()
	es2 := eventstream.NewEventStream()

	var sub2Count atomic.Int32
	var otherCount atomic.Int32
	sub1 := es1.Subscribe(func(interface{}) {})
	sub2 := es1.Subscribe(func(interface{}) { sub2Count.Add(1) })
	otherSub := es2.Subscribe(func(interface{}) { otherCount.Add(1) })

	es1.Unsubscribe(sub1)
	es1.Unsubscribe(nil)
	assert.Equal(t, int32(1), es1.Length())

	// Re-activating and unsubscribing sub1 again must not panic or evict sub2.
	sub1.Activate()
	assert.NotPanics(t, func() {
		es1.Unsubscribe(sub1)
	})

	// Unsubscribing a subscription belonging to another EventStream must not corrupt es1 or deactivate otherSub.
	assert.NotPanics(t, func() {
		es1.Unsubscribe(otherSub)
	})
	assert.True(t, otherSub.IsActive())
	es2.Publish("other")
	assert.Equal(t, int32(1), otherCount.Load())

	assert.Equal(t, int32(1), es1.Length())
	es1.Publish("hello")
	assert.Equal(t, int32(1), sub2Count.Load())

	es1.Unsubscribe(sub2)
	assert.Equal(t, int32(0), es1.Length())
}

func TestEventStream_SubscribeWithPredicateConcurrentPublish(t *testing.T) {
	es := eventstream.NewEventStream()
	var unexpected atomic.Int32
	var delivered atomic.Int32
	var wg sync.WaitGroup
	stable := es.SubscribeWithPredicate(func(interface{}) { delivered.Add(1) }, func(evt interface{}) bool {
		return evt.(int)%2 == 0
	})
	defer es.Unsubscribe(stable)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			es.Publish(i)
		}
	}()

	var subs []*eventstream.Subscription
	for i := 0; i < 20; i++ {
		sub := es.SubscribeWithPredicate(func(evt interface{}) {
			if v, ok := evt.(int); ok && v%2 != 0 {
				unexpected.Add(1)
			}
		}, func(evt interface{}) bool {
			v, ok := evt.(int)
			return ok && v%2 == 0
		})
		subs = append(subs, sub)
	}

	wg.Wait()
	for _, s := range subs {
		es.Unsubscribe(s)
	}
	assert.Equal(t, int32(0), unexpected.Load())
	assert.Equal(t, int32(100), delivered.Load(), "a subscriber must observe the published even events")
	assert.Equal(t, int32(1), es.Length())
}

func TestEventStream_UnsubscribePausedSubscription(t *testing.T) {
	var es eventstream.EventStream
	var first, paused, last int
	firstSub := es.Subscribe(func(interface{}) { first++ })
	pausedSub := es.Subscribe(func(interface{}) { paused++ })
	lastSub := es.Subscribe(func(interface{}) { last++ })

	assert.True(t, pausedSub.Deactivate())
	es.Publish("paused")
	assert.Equal(t, 0, paused)
	assert.Equal(t, int32(3), es.Length(), "pause keeps the registration")
	assert.True(t, pausedSub.Activate())
	es.Publish("resumed")
	assert.Equal(t, 1, paused)

	pausedSub.Deactivate()
	es.Unsubscribe(pausedSub)
	assert.Equal(t, int32(2), es.Length())
	pausedSub.Activate()
	es.Unsubscribe(pausedSub)
	es.Publish("removed")
	assert.Equal(t, 1, paused, "activation cannot register a removed subscription")
	assert.Equal(t, 3, first)
	assert.Equal(t, 3, last)

	lastSub.Deactivate()
	es.Unsubscribe(lastSub)
	firstSub.Deactivate()
	es.Unsubscribe(firstSub)
	assert.Zero(t, es.Length())
}

func TestEventStream_UnsubscribeDuringPublishPreservesSnapshot(t *testing.T) {
	var es eventstream.EventStream
	var second *eventstream.Subscription
	var received []interface{}
	es.Subscribe(func(evt interface{}) {
		if evt == "outer" {
			es.Unsubscribe(second)
			es.Publish("inner") // callbacks may reenter without holding the subscription lock
		}
	})
	second = es.Subscribe(func(evt interface{}) { received = append(received, evt) })

	es.Publish("outer")
	assert.Equal(t, []interface{}{"outer"}, received)
	assert.Equal(t, int32(1), es.Length())
}

func TestEventStream_ConcurrentPauseAndUnsubscribe(t *testing.T) {
	var es eventstream.EventStream
	removed := es.Subscribe(func(interface{}) {})
	var delivered int
	es.Subscribe(func(interface{}) { delivered++ })
	var callers sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 16; i++ {
		callers.Add(1)
		go func() {
			defer callers.Done()
			<-start
			removed.Deactivate()
			es.Unsubscribe(removed)
		}()
	}
	close(start)
	callers.Wait()
	assert.Equal(t, int32(1), es.Length())
	es.Publish("remaining")
	assert.Equal(t, 1, delivered)
}
