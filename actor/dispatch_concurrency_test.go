package actor

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestActorHandlesConcurrentMessageFlood verifies that an actor processes
// all messages sent concurrently without loss or duplication.
func TestActorHandlesConcurrentMessageFlood(t *testing.T) {
	system := NewActorSystem()

	const total, workers = 1000, 10
	var processed int32
	seen := make(map[int]struct{})
	done := make(chan struct{})

	// simple actor increments counter for each int message
	props := PropsFromFunc(func(ctx Context) {
		if message, ok := ctx.Message().(int); ok {
			seen[message] = struct{}{}
			if atomic.AddInt32(&processed, 1) == total {
				close(done)
			}
		}
	})

	pid := system.Root.Spawn(props)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < total/workers; j++ {
				system.Root.Send(pid, worker*(total/workers)+j)
			}
		}(i)
	}
	wg.Wait()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout waiting for messages, processed %d", atomic.LoadInt32(&processed))
	}

	if err := system.Root.StopFuture(pid).Wait(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != total {
		t.Fatalf("expected %d distinct messages, got %d", total, len(seen))
	}
}

type forwardingParent struct {
	childProps *Props
	child      *PID
}

func (p *forwardingParent) Receive(ctx Context) {
	switch ctx.Message().(type) {
	case *Started:
		p.child = ctx.Spawn(p.childProps)
	case int, string:
		ctx.Send(p.child, ctx.Message())
	}
}

// TestSupervisorHandlesChildPanicUnderLoad verifies that a parent actor with a
// supervision strategy restarts a failing child under concurrent message load
// without losing messages or entering an inconsistent state.
func TestSupervisorHandlesChildPanicUnderLoad(t *testing.T) {
	system := NewActorSystem()

	const total = 100
	var processed int32
	seen := make(map[int]struct{})
	done := make(chan struct{})
	restarted := make(chan struct{})
	var starts int

	childProps := PropsFromFunc(func(ctx Context) {
		switch message := ctx.Message().(type) {
		case *Started:
			starts++
			if starts == 2 {
				close(restarted)
			}
		case int:
			seen[message] = struct{}{}
			if atomic.AddInt32(&processed, 1) == total {
				close(done)
			}
		case string:
			panic("boom")
		}
	})

	var restarts int32
	decider := func(reason interface{}) Directive {
		atomic.AddInt32(&restarts, 1)
		return RestartDirective
	}
	supervisor := NewOneForOneStrategy(10, time.Second, decider)

	parentProps := PropsFromProducer(func() Actor {
		return &forwardingParent{childProps: childProps}
	}, WithSupervisor(supervisor))

	pid := system.Root.Spawn(parentProps)

	workers := 10
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < total/workers; j++ {
				system.Root.Send(pid, worker*(total/workers)+j)
			}
		}(i)
	}

	// inject a failure while other messages are in flight
	system.Root.Send(pid, "panic")

	wg.Wait()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout waiting for messages, processed %d", atomic.LoadInt32(&processed))
	}

	// Integer delivery can finish before the panic is handled. Observe the
	// restarted child instead of assuming supervisor ordering.
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for child restart")
	}

	if atomic.LoadInt32(&restarts) != 1 {
		t.Fatalf("expected 1 restart, got %d", atomic.LoadInt32(&restarts))
	}

	if err := system.Root.StopFuture(pid).Wait(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != total {
		t.Fatalf("expected %d distinct messages, got %d", total, len(seen))
	}
}
