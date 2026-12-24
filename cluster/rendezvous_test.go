package cluster

import (
	"fmt"
	"runtime"
	"testing"
)

func Benchmark_Rendezvous_Get(b *testing.B) {

	for _, v := range []int{1, 2, 3, 5, 10, 100, 1000, 2000} {
		members := newMembersForTest(v)
		ms := newDefaultMemberStrategy(nil, "kind").(*simpleMemberStrategy)
		for _, member := range members {
			ms.AddMember(member)
		}
		obj := NewRendezvous()
		obj.UpdateMembers(members)
		testName := fmt.Sprintf("member*%d", v)
		runtime.GC()
		b.Run(testName, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				address := obj.GetByIdentity("kind/0123456789abcdefghijklmnopqrstuvwxyz")
				if address == "" {
					b.Fatalf("empty address res=%d", len(members))
				}
			}
		})
	}
}

func TestDotNetRendezvousPlacement(t *testing.T) {
	first := &Member{Id: "first", Host: "127.0.0.1", Port: 8001, Kinds: []string{"echo"}}
	second := &Member{Id: "second", Host: "127.0.0.1", Port: 8002, Kinds: []string{"echo"}}
	members := Members{first, second}
	identity := NewClusterIdentity("alpha", "echo")

	// Proto.Cluster's RendezvousFast places this identity on the second host.
	compatible := NewDotNetRendezvous()
	compatible.UpdateMembers(members)
	if got := compatible.GetByClusterIdentity(identity); got != second.Address() {
		t.Fatalf(".NET placement = %q, want %q", got, second.Address())
	}

	native := NewRendezvous()
	native.UpdateMembers(members)
	if got := native.GetByClusterIdentity(identity); got != first.Address() {
		t.Fatalf("native placement = %q, want %q", got, first.Address())
	}

	compatible.UpdateMembers(Members{first})
	if got := compatible.GetByClusterIdentity(identity); got != first.Address() {
		t.Fatalf("placement after host removal = %q, want %q", got, first.Address())
	}
}
