package actor

import (
	"math/rand"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPIDSet_Empty(t *testing.T) {
	var s PIDSet
	assert.True(t, s.Empty())
}

func TestPIDSet_Clear(t *testing.T) {
	pids := []*PID{NewPID(localAddress, "p1"), NewPID(localAddress, "p2"), NewPID(localAddress, "p3")}
	s := NewPIDSet(pids...)
	values := s.Values()
	s.Clear()
	assert.True(t, s.Empty())
	// Values borrows the set's storage. No obsolete PID may remain owned by it.
	for i, pid := range pids {
		assert.Nil(t, values[i], "cleared slot %d still retains a PID", i)
		assert.False(t, s.Contains(pid))
	}
	s.Clear()
	s.Add(pids[0])
	assert.Equal(t, []*PID{pids[0]}, s.Values())
	assert.True(t, s.Contains(NewPID(localAddress, "p1")))
}

func TestPIDSet_Remove(t *testing.T) {
	for _, id := range []string{"first", "middle", "last"} {
		t.Run(id, func(t *testing.T) {
			pids := []*PID{NewPID(localAddress, "first"), NewPID(localAddress, "middle"), NewPID(localAddress, "last")}
			s := NewPIDSet(pids...)
			values := s.Values()
			// Membership uses address/id, regardless of pointer or request identity.
			removed := NewPID(localAddress, id)
			removed.RequestId = 42
			assert.True(t, s.Remove(removed))
			assert.False(t, s.Remove(removed))
			assert.False(t, s.Contains(removed))
			assert.Equal(t, 2, s.Len())
			assert.Nil(t, values[2], "vacated slot still retains a PID")
			for _, pid := range pids {
				if pid.Id != id {
					assert.True(t, s.Contains(pid))
					assert.True(t, s.Remove(pid), "surviving PID must remain removable after a swap")
				}
			}
			assert.True(t, s.Empty())
			for _, pid := range values {
				assert.Nil(t, pid)
			}
			s.Add(removed)
			otherAddress := NewPID("other", id)
			s.Add(otherAddress)
			assert.ElementsMatch(t, []*PID{removed, otherAddress}, s.Values())
		})
	}
}

func TestPIDSet_AddSmall(t *testing.T) {
	s := NewPIDSet()
	p1 := NewPID(localAddress, "p1")
	s.Add(p1)
	assert.False(t, s.Empty())
	p1 = NewPID(localAddress, "p1")
	s.Add(p1)
	assert.Equal(t, 1, s.Len())
}

func TestPIDSet_Values(t *testing.T) {
	var s PIDSet
	s.Add(NewPID(localAddress, "p1"))
	s.Add(NewPID(localAddress, "p2"))
	s.Add(NewPID(localAddress, "p3"))
	assert.False(t, s.Empty())

	r := s.Values()
	assert.Len(t, r, 3)
}

func benchmarkPIDSetPIDs(count int) []*PID {
	pids := make([]*PID, count)
	for i := range pids {
		pids[i] = NewPID(localAddress, "p"+strconv.Itoa(i))
	}
	return pids
}

func BenchmarkPIDSet_Add(b *testing.B) {
	pids := benchmarkPIDSetPIDs(500)
	cases := []struct {
		l int
	}{
		{l: 1},
		{l: 5},
		{l: 20},
		{l: 500},
	}

	for _, tc := range cases {
		b.Run("len "+strconv.Itoa(tc.l), func(b *testing.B) {
			pidSetAdd(b, pids[:tc.l])
		})
	}
}

func pidSetAdd(b *testing.B, data []*PID) {
	for i := 0; i < b.N; i++ {
		var s PIDSet
		for j := 0; j < len(data); j++ {
			s.Add(data[j])
		}
	}
}

func BenchmarkPIDSet_AddRemove(b *testing.B) {
	pids := benchmarkPIDSetPIDs(500)
	cases := []struct {
		l int
	}{
		{l: 1},
		{l: 5},
		{l: 20},
		{l: 500},
	}

	for _, tc := range cases {
		b.Run("len "+strconv.Itoa(tc.l), func(b *testing.B) {
			pidSetAddRemove(b, pids[:tc.l])
		})
	}
}

func pidSetAddRemove(b *testing.B, data []*PID) {
	for i := 0; i < b.N; i++ {
		var s PIDSet
		for j := 0; j < len(data); j++ {
			s.Add(data[j])
		}
		for j := 0; j < len(data); j++ {
			s.Remove(data[j])
		}
	}
}

// BenchmarkPIDSet_ClearAndReuse measures cleanup and repopulation of reusable sets.
func BenchmarkPIDSet_ClearAndReuse(b *testing.B) {
	for _, size := range []int{1, 20, 500, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			pids := benchmarkPIDSetPIDs(size)
			set := NewPIDSet(pids...)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				set.Clear()
				for _, pid := range pids {
					set.Add(pid)
				}
			}
		})
	}
}

func BenchmarkPIDSet(b *testing.B) {
	pids := benchmarkPIDSetPIDs(100000)
	cases := []struct {
		l int
	}{
		{l: 1},
		{l: 5},
		{l: 20},
		{l: 500},
		{l: 1000},
		{l: 10000},
		{l: 100000},
	}

	for _, tc := range cases {
		b.Run("len "+strconv.Itoa(tc.l), func(b *testing.B) {
			b.StopTimer()
			var s PIDSet
			for i := 0; i < tc.l; i++ {
				s.Add(pids[i])
			}
			b.StartTimer()

			for i := 0; i < b.N; i++ {
				pid := pids[rand.Intn(len(pids))]

				s.Add(pid)

				s.Remove(s.Get(rand.Intn(s.Len())))
			}
		})
	}
}
