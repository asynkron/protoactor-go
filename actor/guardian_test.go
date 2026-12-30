package actor

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// coldGuardianRegistry lets both initial lookups observe absence before either
// can publish. It delegates storage to the production map and does not create
// guardians or simulate process registration.
type coldGuardianRegistry struct {
	sync.Map
	loads   atomic.Int32
	missed  chan struct{}
	release <-chan struct{}
}

func (r *coldGuardianRegistry) Load(key interface{}) (interface{}, bool) {
	value, ok := r.Map.Load(key)
	if r.loads.Add(1) <= 2 && !ok {
		r.missed <- struct{}{}
		<-r.release
	}
	return value, ok
}

// TestGuardianConcurrentColdLookup forces competing misses and checks identity,
// completed registration, and the absence of orphaned guardian processes.
func TestGuardianConcurrentColdLookup(t *testing.T) {
	system := NewActorSystem()
	t.Cleanup(system.Shutdown)
	release := make(chan struct{})
	registry := &coldGuardianRegistry{
		missed:  make(chan struct{}, 2),
		release: release,
	}
	system.Guardians.guardians = registry
	strategy := NewOneForOneStrategy(1, time.Second, DefaultDecider)
	root := NewRootContext(system, nil).WithGuardian(strategy)
	results := make(chan *PID, 2)
	for range 2 {
		go func() { results <- root.Self() }()
	}
	<-registry.missed
	<-registry.missed
	close(release)

	first, second := <-results, <-results
	require.True(t, first.Equal(second), "competing cold lookups must share a guardian PID")
	require.True(t, first.Equal(root.Self()), "warm lookups must retain the guardian PID")
	process, ok := system.ProcessRegistry.Get(first)
	require.True(t, ok, "the returned guardian must already be registered")
	guardian, ok := process.(*guardianProcess)
	require.True(t, ok)
	require.Same(t, strategy, guardian.strategy)
	require.True(t, first.Equal(guardian.pid), "the registered guardian must already have its PID")
	require.Equal(t, 1, registeredGuardianCount(system), "losing creations must not leave registered guardians")
}

// TestGuardianRegistryIsolation protects strategy and actor-system ownership.
func TestGuardianRegistryIsolation(t *testing.T) {
	firstSystem := NewActorSystem()
	t.Cleanup(firstSystem.Shutdown)
	secondSystem := NewActorSystem()
	t.Cleanup(secondSystem.Shutdown)
	strategy := NewOneForOneStrategy(1, time.Second, DefaultDecider)
	otherStrategy := NewOneForOneStrategy(1, time.Second, DefaultDecider)
	first := NewRootContext(firstSystem, nil).WithGuardian(strategy).Self()
	other := NewRootContext(firstSystem, nil).WithGuardian(otherStrategy).Self()
	require.False(t, first.Equal(other), "distinct strategies must retain distinct guardians")
	require.Equal(t, 2, registeredGuardianCount(firstSystem))

	second := NewRootContext(secondSystem, nil).WithGuardian(strategy).Self()
	firstProcess, firstOK := firstSystem.ProcessRegistry.Get(first)
	secondProcess, secondOK := secondSystem.ProcessRegistry.Get(second)
	require.True(t, firstOK)
	require.True(t, secondOK)
	// Local PID strings can coincide across systems; process ownership cannot.
	require.NotSame(t, firstProcess, secondProcess)
	require.Equal(t, 1, registeredGuardianCount(secondSystem))
	require.Equal(t, 2, registeredGuardianCount(firstSystem))
}

func registeredGuardianCount(system *ActorSystem) int {
	count := 0
	for _, bucket := range system.ProcessRegistry.LocalPIDs.LocalPIDs {
		for _, process := range bucket.Items() {
			if _, ok := process.(*guardianProcess); ok {
				count++
			}
		}
	}
	return count
}
