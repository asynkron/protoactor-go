package cluster

import (
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func TestPidCacheValue_PairIsolation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name                                     string
		identity, kind, otherIdentity, otherKind string
	}{
		{"dots", "a.b", "c", "a", "b.c"},
		{"slashes", "a/b", "c", "a", "b/c"},
		{"colons", "a:b", "c", "a", "b:c"},
		{"zero bytes", "a\x00b", "c", "a", "b\x00c"},
		{"empty strings", "", "a", "a", ""},
		{"unicode", "å.猫", "犬", "å", "猫.犬"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cache := NewPidCache()
			pid := actor.NewPID("member:1", "first")
			otherPID := actor.NewPID("member:2", "second")
			replacement := actor.NewPID("member:3", "replacement")
			check := func(identity, kind string, want *actor.PID) {
				t.Helper()
				got, found := cache.Get(identity, kind)
				if want == nil {
					require.False(t, found)
					require.Nil(t, got)
					return
				}
				require.True(t, found)
				require.True(t, want.Equal(got), "want %v, got %v", want, got)
			}
			check(test.identity, test.kind, nil)
			cache.Set(test.identity, test.kind, pid)
			cache.Set(test.otherIdentity, test.otherKind, otherPID)
			check(test.identity, test.kind, pid)
			check(test.otherIdentity, test.otherKind, otherPID)

			cache.Set(test.identity, test.kind, replacement)
			cache.RemoveByValue(test.identity, test.kind, pid)
			check(test.identity, test.kind, replacement)
			check(test.otherIdentity, test.otherKind, otherPID)
			// Equal PID values need not have the same pointer.
			cache.RemoveByValue(test.identity, test.kind, actor.NewPID("member:3", "replacement"))
			check(test.identity, test.kind, nil)
			check(test.otherIdentity, test.otherKind, otherPID)

			cache.Set(test.identity, test.kind, pid)
			cache.Remove(test.identity, test.kind)
			check(test.identity, test.kind, nil)
			check(test.otherIdentity, test.otherKind, otherPID)
		})
	}
}

func TestPidCacheValue_RemoveByMember(t *testing.T) {
	t.Parallel()
	cache := NewPidCache()
	cache.Set("a.b", "c", actor.NewPID("abc:123", "first"))
	otherPID := actor.NewPID("def:456", "second")
	cache.Set("a", "b.c", otherPID)
	cache.RemoveByMember(&Member{Host: "abc", Port: 123})
	got, found := cache.Get("a.b", "c")
	require.False(t, found)
	require.Nil(t, got)
	got, found = cache.Get("a", "b.c")
	require.True(t, found)
	require.True(t, otherPID.Equal(got))
}
