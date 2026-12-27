package actor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parityDispatcher executes actual mailbox work in a deterministic order.
// It makes pending child shutdown observable without a sleep or OS scheduling.
type parityDispatcher struct{ pending []func() }

func (d *parityDispatcher) Schedule(work func()) { d.pending = append(d.pending, work) }
func (*parityDispatcher) Throughput() int        { return 100 }
func (d *parityDispatcher) step(t *testing.T) {
	t.Helper()
	require.NotEmpty(t, d.pending, "expected scheduled mailbox work")
	work := d.pending[0]
	d.pending = d.pending[1:]
	work()
}
func (d *parityDispatcher) drain(t *testing.T) {
	t.Helper()
	for steps := 0; len(d.pending) > 0; steps++ {
		require.Less(t, steps, 1000, "mailboxes did not quiesce")
		d.step(t)
	}
}

type parityMailboxObserver struct{ restarts []*Restart }

func (*parityMailboxObserver) MailboxStarted()           {}
func (*parityMailboxObserver) MailboxEmpty()             {}
func (*parityMailboxObserver) MessagePosted(interface{}) {}
func (o *parityMailboxObserver) MessageReceived(message interface{}) {
	if restart, ok := message.(*Restart); ok {
		o.restarts = append(o.restarts, restart)
	}
}

// TestSupervisionFailureRestartMessage uses a real failing actor and mailbox;
// the observer sees the delivered system message after the restart completes.
func TestSupervisionFailureRestartMessage(t *testing.T) {
	for _, route := range []string{"root", "guardian", "parent"} {
		for _, kind := range []string{"one-for-one", "all-for-one", "restarting", "backoff"} {
			if route == "root" && kind != "one-for-one" || route == "guardian" && kind == "all-for-one" {
				// Default root supervision is one-for-one. Guardians intentionally
				// do not enumerate children; all-for-one is a parent strategy.
				continue
			}
			t.Run(route+"/"+kind, func(t *testing.T) {
				system := NewActorSystem()
				t.Cleanup(system.Shutdown)
				dispatcher, observer := &parityDispatcher{}, &parityMailboxObserver{}
				reason := errors.New("original actor failure")
				var strategy SupervisorStrategy
				var clock *backoffTestClock
				switch kind {
				case "one-for-one":
					strategy = NewOneForOneStrategy(10, time.Second, DefaultDecider)
				case "all-for-one":
					strategy = NewAllForOneStrategy(10, time.Second, DefaultDecider)
				case "restarting":
					strategy = NewRestartingStrategy()
				case "backoff":
					strategy, clock = newBackoffTestStrategy(time.Minute, time.Second, 0)
				}
				started := 0
				props := PropsFromFunc(func(ctx Context) {
					switch message := ctx.Message().(type) {
					case *Started:
						started++
					case error:
						panic(message)
					}
				}, WithDispatcher(dispatcher), WithMailbox(Unbounded(observer)))
				var child, owner *PID
				if route == "guardian" {
					props.Configure(WithGuardian(strategy))
				}
				if route == "parent" {
					owner = system.Root.Spawn(PropsFromFunc(func(ctx Context) {
						if _, ok := ctx.Message().(*Started); ok {
							child = ctx.Spawn(props)
						}
					}, WithDispatcher(dispatcher), WithSupervisor(strategy)))
				} else {
					child = system.Root.Spawn(props)
				}
				dispatcher.drain(t)
				require.Equal(t, 1, started)
				system.Root.Send(child, reason)
				dispatcher.drain(t)
				if clock != nil {
					require.Empty(t, observer.restarts, "backoff should wait for its timer")
					clock.advance(time.Second)
					dispatcher.drain(t)
				}
				require.Len(t, observer.restarts, 1)
				assert.Same(t, reason, observer.restarts[0].Reason)
				assert.Equal(t, 2, started)
				if owner != nil {
					system.Root.Stop(owner)
				} else {
					system.Root.Stop(child)
				}
				dispatcher.drain(t)
			})
		}
	}
}

func TestSupervisionSiblingLifecycles(t *testing.T) {
	for _, strategyCase := range parityStrategies() {
		for _, directive := range []Directive{ResumeDirective, RestartDirective, StopDirective} {
			t.Run(strategyCase.name+"/"+directive.String(), func(t *testing.T) {
				system := NewActorSystem()
				t.Cleanup(system.Shutdown)
				dispatcher := &parityDispatcher{}
				var children [2]*PID
				var starts, restarts, stops, pings [2]int
				observers := [2]*parityMailboxObserver{{}, {}}
				reason := errors.New("child failure")
				parent := system.Root.Spawn(PropsFromFunc(func(ctx Context) {
					if _, ok := ctx.Message().(*Started); !ok {
						return
					}
					for index := range children {
						children[index] = ctx.Spawn(PropsFromFunc(func(childCtx Context) {
							switch message := childCtx.Message().(type) {
							case *Started:
								starts[index]++
							case *Restarting:
								restarts[index]++
							case *Stopped:
								stops[index]++
							case string:
								pings[index]++
							case error:
								panic(message)
							}
						}, WithDispatcher(dispatcher), WithMailbox(Unbounded(observers[index]))))
					}
				}, WithDispatcher(dispatcher), WithSupervisor(strategyCase.make(10, time.Second,
					func(*PID, interface{}) Directive { return directive }))))
				dispatcher.drain(t)
				system.Root.Send(children[0], reason)
				dispatcher.drain(t)
				for _, child := range children {
					system.Root.Send(child, "ping")
				}
				dispatcher.drain(t)
				wantStarts, wantRestarts, wantStops, wantPings := [2]int{1, 1}, [2]int{}, [2]int{}, [2]int{1, 1}
				for index := range children {
					if index == 1 && !strategyCase.all {
						continue
					}
					switch directive {
					case RestartDirective:
						wantStarts[index], wantRestarts[index] = 2, 1
						require.Len(t, observers[index].restarts, 1)
						assert.Same(t, reason, observers[index].restarts[0].Reason)
					case StopDirective:
						wantStops[index], wantPings[index] = 1, 0
					}
				}
				assert.Equal(t, wantStarts, starts)
				assert.Equal(t, wantRestarts, restarts)
				assert.Equal(t, wantStops, stops)
				assert.Equal(t, wantPings, pings)
				system.Root.Stop(parent)
				dispatcher.drain(t)
			})
		}
	}
}

type parityCleanupActor struct {
	receive ReceiveFunc
	close   func() error
}

func (a *parityCleanupActor) Receive(ctx Context) { a.receive(ctx) }
func (a *parityCleanupActor) Close() error        { return a.close() }

// TestActorCleanupOrdering covers child completion, replacement, final stop,
// repeat teardown messages, lifetime cancellation and actors without io.Closer.
func TestActorCleanupOrdering(t *testing.T) {
	for _, cleanup := range []bool{false, true} {
		t.Run(fmt.Sprintf("closer_%t", cleanup), func(t *testing.T) {
			system := NewActorSystem()
			t.Cleanup(system.Shutdown)
			dispatcher := &parityDispatcher{}
			var trace []string
			var closed []int
			instances := 0
			props := PropsFromProducer(func() Actor {
				instances++
				id := instances
				trace = append(trace, fmt.Sprintf("produce%d", id))
				receive := ReceiveFunc(func(ctx Context) {
					switch ctx.Message().(type) {
					case *Started:
						assert.NoError(t, LifetimeContext(ctx).Err(), "replacement has a fresh lifetime")
						trace = append(trace, fmt.Sprintf("started%d", id))
						if id == 1 {
							ctx.Spawn(PropsFromFunc(func(childCtx Context) {
								switch childCtx.Message().(type) {
								case *Stopping:
									trace = append(trace, "child-stopping")
								case *Stopped:
									trace = append(trace, "child-stopped")
								}
							}, WithDispatcher(dispatcher)))
						}
					case *Restarting:
						assert.ErrorIs(t, LifetimeContext(ctx).Err(), context.Canceled)
						trace = append(trace, fmt.Sprintf("restarting%d", id))
					case *Terminated:
						trace = append(trace, "child-terminated")
					case *Stopping:
						trace = append(trace, fmt.Sprintf("stopping%d", id))
					case *Stopped:
						trace = append(trace, fmt.Sprintf("stopped%d", id))
					case string:
						panic("failure")
					}
				})
				if !cleanup {
					return receive
				}
				return &parityCleanupActor{receive: receive, close: func() error {
					closed = append(closed, id)
					trace = append(trace, fmt.Sprintf("close%d", id))
					return nil
				}}
			}, WithDispatcher(dispatcher))
			pid := system.Root.Spawn(props)
			dispatcher.drain(t)
			process, found := system.ProcessRegistry.Get(pid)
			require.True(t, found)
			system.Root.Send(pid, "fail")
			dispatcher.step(t) // Restarting delivered; child stop is still pending.
			assert.Equal(t, []string{"produce1", "started1", "restarting1"}, trace)
			assert.Empty(t, closed)
			dispatcher.drain(t)
			want := []string{"produce1", "started1", "restarting1", "child-stopping", "child-stopped", "child-terminated"}
			if cleanup {
				want = append(want, "close1")
				assert.Equal(t, []int{1}, closed)
			}
			want = append(want, "produce2", "started2")
			assert.Equal(t, want, trace)
			system.Root.Stop(pid)
			dispatcher.drain(t)
			want = append(want, "stopping2", "stopped2")
			if cleanup {
				want = append(want, "close2")
				assert.Equal(t, []int{1, 2}, closed)
			}
			// Retain the original process to exercise actual dispatch after removal.
			process.SendSystemMessage(pid, &Restart{Reason: "late restart"})
			process.SendSystemMessage(pid, &Stop{})
			dispatcher.drain(t)
			assert.Equal(t, want, trace)
			assert.Equal(t, 2, instances)
		})
	}
}

func TestActorCleanupFailureStopsWithoutReplacement(t *testing.T) {
	for _, panics := range []bool{false, true} {
		t.Run(fmt.Sprintf("panic_%t", panics), func(t *testing.T) {
			logs := &supervisionLog{}
			system := NewActorSystem(WithLoggerFactory(func(*ActorSystem) *slog.Logger { return slog.New(logs) }))
			t.Cleanup(system.Shutdown)
			dispatcher := &parityDispatcher{}
			instances, closes, stopped := 0, 0, 0
			failure := errors.New("cleanup failed")
			props := PropsFromProducer(func() Actor {
				instances++
				return &parityCleanupActor{
					receive: func(ctx Context) {
						switch ctx.Message().(type) {
						case *Stopped:
							stopped++
						case string:
							panic("receive failed")
						}
					},
					close: func() error {
						closes++
						if panics {
							panic(failure)
						}
						return failure
					},
				}
			}, WithDispatcher(dispatcher))
			pid := system.Root.Spawn(props)
			dispatcher.drain(t)
			process, found := system.ProcessRegistry.Get(pid)
			require.True(t, found)
			watcher := NewFuture(system, 5*time.Second)
			pid.sendSystemMessage(system, &Watch{Watcher: watcher.PID()})
			system.Root.Send(pid, "fail")
			dispatcher.drain(t)
			require.NoError(t, watcher.Wait(), "cleanup failure must notify watchers of termination")
			process.SendSystemMessage(pid, &Restart{})
			process.SendSystemMessage(pid, &Stop{})
			dispatcher.drain(t)
			assert.Equal(t, 1, instances)
			assert.Equal(t, 1, closes)
			assert.Equal(t, 1, stopped)
			_, found = system.ProcessRegistry.Get(pid)
			assert.False(t, found)
			records := logs.matching("Actor cleanup failed; stopping instead of restarting")
			require.Len(t, records, 1)
			assert.Equal(t, slog.LevelError, records[0].Level)
		})
	}
}

func TestActorCleanupReplacementProducerFailure(t *testing.T) {
	system := NewActorSystem()
	t.Cleanup(system.Shutdown)
	dispatcher := &parityDispatcher{}
	instances := 0
	var closed []int
	var started []int
	props := PropsFromProducer(func() Actor {
		instances++
		id := instances
		if id == 2 {
			panic("replacement producer failed")
		}
		return &parityCleanupActor{
			receive: func(ctx Context) {
				switch ctx.Message().(type) {
				case *Started:
					started = append(started, id)
				case string:
					panic("receive failed")
				}
			},
			close: func() error { closed = append(closed, id); return nil },
		}
	}, WithDispatcher(dispatcher))
	pid := system.Root.Spawn(props)
	dispatcher.drain(t)
	system.Root.Send(pid, "fail")
	dispatcher.drain(t)
	assert.Equal(t, []int{1, 3}, started)
	assert.Equal(t, []int{1}, closed, "a failed producer must not close the old incarnation twice")
	system.Root.Stop(pid)
	dispatcher.drain(t)
	assert.Equal(t, []int{1, 3}, closed)
}
