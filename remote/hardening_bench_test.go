package remote

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

func BenchmarkBlockListLookup(b *testing.B) {
	list := NewBlockList()
	list.Block("peer-a", "peer-b", "peer-c")
	b.ReportAllocs()
	for b.Loop() {
		if list.IsBlocked("peer-d") {
			b.Fatal("unexpected match")
		}
	}
}

func BenchmarkRemoteSerialize(b *testing.B) {
	request := &ActorPidRequest{Name: "orders", Kind: "worker"}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := Serialize(request, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRemoteBatch32(b *testing.B) {
	system := actor.NewActorSystem()
	b.Cleanup(system.Shutdown)
	receiver := &batchReceiver{}
	if _, ok := system.ProcessRegistry.Add(receiver, "worker"); !ok {
		b.Fatal("register receiver")
	}
	reader := newEndpointReader(NewRemote(system, Configure("127.0.0.1", 0)))
	payload, name, err := Serialize(&ActorPidRequest{Name: "orders", Kind: "worker"}, 0)
	if err != nil {
		b.Fatal(err)
	}
	batch := &MessageBatch{TypeNames: []string{name}, Targets: []string{"worker"}, Senders: []*actor.PID{actor.NewPID("peer", "caller")}}
	for range 32 {
		batch.Envelopes = append(batch.Envelopes, &MessageEnvelope{Sender: 1, MessageData: payload})
	}
	b.ReportAllocs()
	for b.Loop() {
		receiver.deliveries = receiver.deliveries[:0]
		if err := reader.onMessageBatch(batch); err != nil {
			b.Fatal(err)
		}
		if len(receiver.deliveries) != 32 {
			b.Fatal("lost batch delivery")
		}
	}
}

func BenchmarkRemoteMailboxBurst(b *testing.B) {
	config := Configure("127.0.0.1", 0)
	producer := endpointWriterMailboxProducer(config.EndpointWriterBatchSize, config.EndpointWriterQueueSize)
	message := &remoteDeliver{}
	b.ReportAllocs()
	for b.Loop() {
		queue := producer().(*endpointWriterMailbox).userMailbox
		for range 4096 {
			queue.Push(message)
		}
		for !queue.Empty() {
			queue.PopMany(1000)
		}
	}
}

func BenchmarkRemoteRoundTrip(b *testing.B) {
	start := func() *actor.ActorSystem {
		system := actor.NewActorSystem()
		b.Cleanup(system.Shutdown)
		r := NewRemote(system, Configure("127.0.0.1", 0))
		r.Start()
		b.Cleanup(func() { r.Shutdown(true) })
		return system
	}
	server, client := start(), start()
	local := server.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if msg, ok := ctx.Message().(*ActorPidRequest); ok {
			ctx.Respond(msg)
		}
	}))
	// Never share the server-side PID cache with the client.
	target := actor.NewPID(server.Address(), local.Id)
	request := &ActorPidRequest{Name: "orders", Kind: "worker"}
	roundTrip := func() {
		result, err := client.Root.RequestFuture(target, request, 5*time.Second).Result()
		if err != nil || result.(*ActorPidRequest).Name != "orders" {
			b.Fatalf("round trip: %v", err)
		}
	}
	roundTrip()
	b.ReportAllocs()
	for b.Loop() {
		roundTrip()
	}
}
