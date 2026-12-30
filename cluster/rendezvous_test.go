package cluster

import (
	"fmt"
	"runtime"
	"testing"
)

func Benchmark_Rendezvous_Get(b *testing.B) {

	for _, memberCount := range []int{1, 2, 3, 5, 10, 100, 1000, 2000} {
		members := newMembersForTest(memberCount)
		router := NewRendezvous()
		router.UpdateMembers(members)
		testName := fmt.Sprintf("member*%d", memberCount)
		runtime.GC()
		b.Run(testName, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				address := router.GetByIdentity("kind/0123456789abcdefghijklmnopqrstuvwxyz")
				if address == "" {
					b.Fatalf("empty address res=%d", len(members))
				}
			}
		})
	}
}

func TestRendezvousGetByIdentity(t *testing.T) {
	for _, mode := range []struct {
		name      string
		newRouter func() *Rendezvous
	}{
		{"native", NewRendezvous},
		{"dotnet", NewDotNetRendezvous},
	} {
		t.Run(mode.name, func(t *testing.T) {
			for _, populated := range []bool{false, true} {
				t.Run(fmt.Sprintf("populated=%t", populated), func(t *testing.T) {
					router := mode.newRouter()
					if populated {
						router.UpdateMembers(Members{&Member{Id: "host", Host: "127.0.0.1", Port: 8001, Kinds: []string{"echo", ""}}})
					}
					for _, lookup := range []struct {
						input string
						want  string
					}{
						{"", ""},
						{"echo", ""},
						{"unknown", ""},
						{"unknown/alpha", ""},
						{"echo/alpha", "127.0.0.1:8001"},
						{"echo/alpha/beta", "127.0.0.1:8001"},
						{"echo/", "127.0.0.1:8001"},
						{"/alpha", "127.0.0.1:8001"},
						{"/", "127.0.0.1:8001"},
					} {
						want := lookup.want
						if !populated {
							want = ""
						}
						if got := router.GetByIdentity(lookup.input); got != want {
							t.Errorf("GetByIdentity(%q) = %q, want %q", lookup.input, got, want)
						}
					}
				})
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

	// Combined lookup must pass the entire suffix to the existing placement API.
	for _, router := range []*Rendezvous{native, compatible} {
		for _, suffix := range []string{"alpha", "alpha/beta", "alpha/beta/gamma"} {
			want := router.GetByClusterIdentity(NewClusterIdentity(suffix, "echo"))
			if got := router.GetByIdentity("echo/" + suffix); got != want {
				t.Errorf("combined lookup for %q = %q, want %q", suffix, got, want)
			}
		}
	}

	compatible.UpdateMembers(Members{first})
	if got := compatible.GetByClusterIdentity(identity); got != first.Address() {
		t.Fatalf("placement after host removal = %q, want %q", got, first.Address())
	}
}
