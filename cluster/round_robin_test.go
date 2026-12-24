package cluster

import (
	"math"
	"testing"
)

func TestSimpleRoundRobinSelection(t *testing.T) {
	members := Members{
		{Host: "first", Port: 8001},
		{Host: "second", Port: 8002},
		{Host: "third", Port: 8003},
	}
	for _, test := range []struct {
		name    string
		members Members
		counter uint64
		want    []string
	}{
		{
			name: "empty",
			want: []string{"", ""},
		},
		{
			name:    "single member",
			members: members[:1],
			counter: math.MaxUint32,
			want:    []string{"first:8001", "first:8001"},
		},
		{
			name:    "ordinary rotation",
			members: members,
			want:    []string{"second:8002", "third:8003", "first:8001", "second:8002"},
		},
		{
			name:    "past signed boundary",
			members: members,
			counter: math.MaxInt32 - 1,
			want:    []string{"second:8002", "third:8003", "first:8001", "second:8002"},
		},
		{
			name:    "past unsigned 32-bit boundary",
			members: members,
			counter: math.MaxUint32 - 1,
			want:    []string{"first:8001", "second:8002", "third:8003", "first:8001", "second:8002"},
		},
		{
			name:    "unsigned wrap",
			members: members,
			counter: math.MaxUint64 - 1,
			// The counter restarts at zero on wrap, then continues rotating.
			want: []string{"first:8001", "first:8001", "second:8002", "third:8003", "first:8001"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			strategy := &simpleMemberStrategy{members: test.members}
			selector := NewSimpleRoundRobin(strategy)
			// Seed the boundary directly rather than making billions of selections.
			selector.index.Store(test.counter)
			for i, want := range test.want {
				if got := selector.GetByRoundRobin(); got != want {
					t.Fatalf("selection %d: got %q, want %q", i, got, want)
				}
			}
		})
	}
}
