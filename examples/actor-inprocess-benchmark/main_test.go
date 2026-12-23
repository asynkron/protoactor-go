package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

func TestPingWorkloadCompletesExactMessageCount(t *testing.T) {
	for _, messageCount := range []int{0, 3, 10, 23} {
		t.Run(fmt.Sprint(messageCount), func(t *testing.T) {
			system := actor.NewActorSystem()
			defer system.Shutdown()
			completed := make(chan struct{})
			client := system.Root.Spawn(actor.PropsFromProducer(newPingActor(func() { close(completed) }, messageCount, 10)))
			defer func() {
				if err := system.Root.StopFuture(client).Wait(); err != nil {
					t.Error(err)
				}
			}()
			count := 0
			echo := system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				if msg, ok := ctx.Message().(*Msg); ok {
					count++
					ctx.Send(msg.Sender, &Msg{Sender: ctx.Self()})
				}
			}))
			defer func() {
				if err := system.Root.StopFuture(echo).Wait(); err != nil {
					t.Error(err)
				}
			}()
			system.Root.Send(client, &Start{Sender: echo})
			select {
			case <-completed:
			case <-time.After(10 * time.Second):
				t.Fatal("ping workload did not complete")
			}
			// Completion follows all echo replies, providing synchronization
			// for count without a sleep or a machine-speed assertion.
			if count != messageCount {
				t.Fatalf("echo received %d messages, want %d", count, messageCount)
			}
		})
	}
}
