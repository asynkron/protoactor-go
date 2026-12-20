package eventstream

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEventStream_UnsubscribeDoubleAndCrossStreamDoesNotCorrupt(t *testing.T) {
	es1 := NewEventStream()
	es2 := NewEventStream()

	var sub2Count atomic.Int32
	var otherCount atomic.Int32
	sub1 := es1.Subscribe(func(interface{}) {})
	sub2 := es1.Subscribe(func(interface{}) { sub2Count.Add(1) })
	otherSub := es2.Subscribe(func(interface{}) { otherCount.Add(1) })

	es1.Unsubscribe(sub1)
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
	es := NewEventStream()
	var unexpected atomic.Int32
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			es.Publish(i)
		}
	}()

	var subs []*Subscription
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
}
