package persistence

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func replayStrings(provider *InMemoryProvider, name string, start, end int) []string {
	var values []string
	provider.GetEvents(name, start, end, func(event interface{}) {
		values = append(values, event.(*wrapperspb.StringValue).Value)
	})
	return values
}

func TestInMemoryConcurrentInitializationAndReplay(t *testing.T) {
	provider := NewInMemoryProvider(0)
	const writers = 32
	start := make(chan struct{})
	var done sync.WaitGroup
	for i := range writers {
		done.Add(1)
		go func() {
			defer done.Done()
			<-start
			provider.PersistEvent("shared", i, wrapperspb.String(fmt.Sprint(i)))
			provider.PersistSnapshot("shared", i, wrapperspb.Int32(int32(i)))
			provider.GetSnapshot("shared")
			provider.GetEvents("shared", 0, 0, func(interface{}) {})
		}()
	}
	close(start)
	done.Wait()
	want := make([]string, writers)
	for i := range writers {
		want[i] = fmt.Sprint(i)
	}
	require.ElementsMatch(t, want, replayStrings(provider, "shared", 0, 0))
	_, _, ok := provider.GetSnapshot("shared")
	require.True(t, ok)
}

func TestInMemoryReplayAllowsReentrantMutation(t *testing.T) {
	provider := NewInMemoryProvider(0)
	provider.PersistEvent("actor", 0, wrapperspb.String("first"))
	provider.PersistEvent("actor", 1, wrapperspb.String("second"))
	var replayed []string
	provider.GetEvents("actor", 0, 0, func(event interface{}) {
		replayed = append(replayed, event.(*wrapperspb.StringValue).Value)
		if len(replayed) == 1 {
			provider.PersistSnapshot("actor", 2, wrapperspb.String("snapshot"))
			provider.DeleteEvents("actor", 1)
			provider.PersistEvent("actor", 2, wrapperspb.String("later"))
		}
	})
	require.Equal(t, []string{"first", "second"}, replayed)
	require.Equal(t, []string{"later"}, replayStrings(provider, "actor", 2, 0))
}

func TestInMemoryRetentionPreservesAbsoluteIndices(t *testing.T) {
	provider := NewInMemoryProvider(0)
	for i, value := range []string{"a", "b", "c", "d"} {
		provider.PersistEvent("actor", i, wrapperspb.String(value))
	}
	provider.PersistSnapshot("actor", 2, wrapperspb.String("snapshot"))
	provider.DeleteEvents("actor", 1)
	require.Equal(t, []string{"c"}, replayStrings(provider, "actor", 2, 3))
	require.Equal(t, []string{"c", "d"}, replayStrings(provider, "actor", 0, 0))
	provider.DeleteEvents("actor", 99)
	provider.PersistEvent("actor", 4, wrapperspb.String("e"))
	require.Equal(t, []string{"e"}, replayStrings(provider, "actor", 4, 0))
	provider.DeleteSnapshots("actor", 1)
	_, index, ok := provider.GetSnapshot("actor")
	require.True(t, ok)
	require.Equal(t, 2, index)
	provider.DeleteSnapshots("actor", 2)
	_, _, ok = provider.GetSnapshot("actor")
	require.False(t, ok)
	require.Empty(t, replayStrings(provider, "unknown", 10, 0))
}
