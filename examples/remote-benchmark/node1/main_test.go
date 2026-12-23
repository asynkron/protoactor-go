package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"remotebenchmark/messages"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
)

func TestRemoteIterationCompletionAndCancellation(t *testing.T) {
	for _, cancelWorkload := range []bool{false, true} {
		name := "complete"
		if cancelWorkload {
			name = "cancel while awaiting replies"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stopped := make(chan struct{})
			count := 0
			var sender *actor.PID
			server := actor.NewActorSystem()
			defer server.Shutdown()
			serverTransport := remote.NewRemote(server, remote.Configure("127.0.0.1", 0))
			serverTransport.Register("echo", actor.PropsFromFunc(func(ctx actor.Context) {
				switch msg := ctx.Message().(type) {
				case *messages.StartRemote:
					sender = msg.Sender
					ctx.Respond(&messages.Start{})
				case *messages.Ping:
					count++
					if cancelWorkload {
						cancel()
					} else {
						ctx.Send(sender, &messages.Pong{})
					}
				case *actor.Stopped:
					close(stopped)
				}
			}))
			serverTransport.Start()
			defer serverTransport.Shutdown(true)

			client := actor.NewActorSystem()
			defer client.Shutdown()
			clientTransport := remote.NewRemote(client, remote.Configure("127.0.0.1", 0))
			clientTransport.Start()
			defer clientTransport.Shutdown(true)

			elapsed, err := runIteration(ctx, client, clientTransport, server.Address(), 32)
			if cancelWorkload {
				if !errors.Is(err, context.Canceled) || elapsed != 0 {
					t.Fatalf("cancelled workload reported completion: elapsed=%v err=%v", elapsed, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			select {
			case <-stopped:
			case <-time.After(10 * time.Second):
				t.Fatal("iteration did not stop its remote actor")
			}
			if !cancelWorkload && count != 32 {
				t.Fatalf("peer received %d pings, want 32", count)
			}
		})
	}
}

func TestCancelledIterationDoesNotStartWork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// No system or transport is needed when cancellation precedes the run.
	elapsed, err := runIteration(ctx, nil, nil, "unused", 32)
	if !errors.Is(err, context.Canceled) || elapsed != 0 {
		t.Fatalf("elapsed=%v err=%v", elapsed, err)
	}
}
