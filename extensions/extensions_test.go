package extensions_test

import (
	"sync"
	"testing"

	"github.com/asynkron/protoactor-go/extensions"
	"github.com/stretchr/testify/require"
)

type testExtension struct {
	id extensions.ExtensionID
}

func (e *testExtension) ExtensionID() extensions.ExtensionID {
	return e.id
}

func TestExtensionsGeneratedIDsBeyondFormerCapacity(t *testing.T) {
	registry := extensions.NewExtensions()
	// Allocate rather than reset the process-wide allocator or assume its start.
	instances := make([]*testExtension, 105)
	for i := range instances {
		instances[i] = &testExtension{id: extensions.NextExtensionID()}
	}
	require.GreaterOrEqual(t, int(instances[len(instances)-1].id), 100)
	for _, instance := range instances {
		registry.Register(instance)
	}
	for _, instance := range instances {
		require.Same(t, instance, registry.Get(instance.id))
	}

	missingID := extensions.NextExtensionID()
	require.Nil(t, registry.Get(missingID))
	original := instances[len(instances)-1]
	replacement := &testExtension{id: original.id}
	registry.Register(replacement)
	require.Same(t, replacement, registry.Get(original.id))
	require.Same(t, instances[0], registry.Get(instances[0].id))

	otherRegistry := extensions.NewExtensions()
	require.Nil(t, otherRegistry.Get(original.id))
	otherInstance := &testExtension{id: original.id}
	otherRegistry.Register(otherInstance)
	require.Same(t, otherInstance, otherRegistry.Get(original.id))
	require.Same(t, replacement, registry.Get(original.id))
}

func TestExtensionsConcurrentRegistrationAndLookup(t *testing.T) {
	registry := extensions.NewExtensions()
	const workers = 32
	instances := make([]*testExtension, workers)
	for i := range instances {
		instances[i] = &testExtension{id: extensions.NextExtensionID()}
	}
	stable := &testExtension{id: extensions.NextExtensionID()}
	registry.Register(stable)
	start := make(chan struct{})
	results := make(chan bool, workers)
	var workersDone sync.WaitGroup
	for _, instance := range instances {
		workersDone.Add(1)
		go func(instance *testExtension) {
			defer workersDone.Done()
			<-start
			for range 100 {
				registry.Register(instance)
				if registry.Get(instance.id) != instance || registry.Get(stable.id) != stable {
					results <- false
					return
				}
			}
			results <- true
		}(instance)
	}
	close(start)
	workersDone.Wait()
	close(results)
	for ok := range results {
		require.True(t, ok, "concurrent access must retain registered instances")
	}
	for _, instance := range instances {
		require.Same(t, instance, registry.Get(instance.id))
	}
}

type callbackExtension struct {
	id func() extensions.ExtensionID
}

func (e *callbackExtension) ExtensionID() extensions.ExtensionID {
	return e.id()
}

func TestExtensionsIDCallbackCanReadRegistry(t *testing.T) {
	registry := extensions.NewExtensions()
	previous := &testExtension{id: extensions.NextExtensionID()}
	registry.Register(previous)
	id := extensions.NextExtensionID()
	instance := &callbackExtension{id: func() extensions.ExtensionID {
		require.Same(t, previous, registry.Get(previous.id))
		return id
	}}
	registry.Register(instance)
	require.Same(t, instance, registry.Get(id))
}
