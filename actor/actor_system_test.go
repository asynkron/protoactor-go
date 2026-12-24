package actor

import (
	"sync"
	"testing"
)

func TestActorSystemConcurrentShutdown(t *testing.T) {
	system := NewActorSystem()
	var calls sync.WaitGroup
	for range 8 {
		calls.Go(system.Shutdown)
	}
	calls.Wait()
	if !system.IsStopped() {
		t.Fatal("shutdown did not signal the actor system")
	}
}
