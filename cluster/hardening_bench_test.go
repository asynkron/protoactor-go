package cluster

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/asynkron/protoactor-go/remote"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func BenchmarkGossipDelta(b *testing.B) {
	for _, ack := range []bool{false, true} {
		name := "pending"
		if ack {
			name = "acknowledged"
		}
		b.Run(name, func(b *testing.B) {
			blocked := remote.NewBlockList()
			inf := newInformer("self", blocked.BlockedMembers, 3, 50, slog.Default())
			inf.SetState("orders", wrapperspb.String("local"))
			for i := range 16 {
				source := newInformer(fmt.Sprintf("test@10.0.0.%d:8000", i+1), blocked.BlockedMembers, 3, 50, slog.Default())
				source.SetState("orders", wrapperspb.String("ready"))
				inf.ReceiveState(source.GetMemberStateDelta("self").State)
			}
			if ack {
				inf.GetMemberStateDelta("target").CommitOffsets()
			}
			b.ReportAllocs()
			for b.Loop() {
				delta := inf.GetMemberStateDelta("target")
				if delta.HasState == ack {
					b.Fatal("invalid delta")
				}
			}
		})
	}
}

func BenchmarkPubSubBatch32(b *testing.B) {
	batch := &PubSubBatch{}
	for range 32 {
		batch.Envelopes = append(batch.Envelopes, wrapperspb.String("orders"))
	}
	b.ReportAllocs()
	for b.Loop() {
		wire, err := batch.Serialize()
		if err != nil {
			b.Fatal(err)
		}
		got, err := wire.Deserialize()
		if err != nil || len(got.(*PubSubBatch).Envelopes) != 32 {
			b.Fatal("lost batch")
		}
	}
}

func BenchmarkMemberLookup(b *testing.B) {
	c := newClusterForTest("lookup", nil)
	b.Cleanup(c.ActorSystem.Shutdown)
	c.MemberList.UpdateClusterTopology(newMembersForTest(16))
	b.ReportAllocs()
	for b.Loop() {
		if !c.MemberList.ContainsMemberID("memberId-12") {
			b.Fatal("missing member")
		}
	}
}

func BenchmarkTopologyHash(b *testing.B) {
	for _, size := range []int{8, 64, 300} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			members := newMembersForTest(size)
			for i, m := range members {
				m.Id = fmt.Sprintf("member%06dBoundToState%08x", size-i, i)
			}
			b.ReportAllocs()
			for b.Loop() {
				if TopologyHash(members) == 0 {
					b.Fatal("empty topology hash")
				}
			}
		})
	}
}

func BenchmarkTopologyRefresh(b *testing.B) {
	c := newClusterForTest("refresh", nil)
	b.Cleanup(c.ActorSystem.Shutdown)
	members := newMembersForTest(32)
	c.MemberList.UpdateClusterTopology(members)
	b.ReportAllocs()
	for b.Loop() {
		c.MemberList.UpdateClusterTopology(members)
	}
}
