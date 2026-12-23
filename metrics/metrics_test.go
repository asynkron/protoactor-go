package metrics

import (
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProtoMetricsConcurrentRegistrationAndLookup(t *testing.T) {
	registry := NewProtoMetrics(slog.New(slog.NewTextHandler(io.Discard, nil)))
	const workers = 32
	instances := make([]*ActorMetrics, workers)
	for i := range instances {
		instances[i] = &ActorMetrics{}
	}
	start := make(chan struct{})
	results := make(chan bool, workers)
	var workersDone sync.WaitGroup
	for i, instance := range instances {
		workersDone.Add(1)
		go func(index int, instance *ActorMetrics) {
			defer workersDone.Done()
			<-start
			key := fmt.Sprintf("worker-%d", index)
			registry.Register(key, instance)
			registry.Register("shared", instance)
			for range 100 {
				if registry.Get(key) != instance || registry.Get(InternalActorMetrics) != registry.Instruments() {
					results <- false
					return
				}
			}
			results <- true
		}(i, instance)
	}
	close(start)
	workersDone.Wait()
	close(results)
	for ok := range results {
		require.True(t, ok, "registered instances must retain their identity")
	}
	winner := registry.Get("shared")
	found := false
	for _, instance := range instances {
		found = found || winner == instance
	}
	require.True(t, found, "the shared key must retain one of its registered instances")
	registry.Register("shared", &ActorMetrics{})
	require.Same(t, winner, registry.Get("shared"), "first registration must win")
	require.Nil(t, registry.Get("unknown"))
	registry.Register("nil", nil)
	registry.Register("nil", &ActorMetrics{})
	require.Nil(t, registry.Get("nil"), "a nil registration still reserves its key")
}
