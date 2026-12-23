package cluster

import (
	"strconv"

	"github.com/asynkron/protoactor-go/actor"
	cmap "github.com/orcaman/concurrent-map"
)

// PidCacheValue stores actor PIDs for quick lookups.
type PidCacheValue struct {
	cache cmap.ConcurrentMap
}

// NewPidCache constructs a new PID cache.
func NewPidCache() *PidCacheValue {
	pidCache := &PidCacheValue{
		cache: cmap.New(),
	}

	return pidCache
}

func key(identity string, kind string) string {
	// Prefix the identity's byte length so arbitrary strings cannot alias.
	return strconv.Itoa(len(identity)) + ":" + identity + kind
}

// Get returns the cached PID for an identity and kind.
func (c *PidCacheValue) Get(identity string, kind string) (*actor.PID, bool) {
	k := key(identity, kind)
	v, ok := c.cache.Get(k)

	if !ok {
		return nil, false
	}

	return v.(*actor.PID), true
}

// Set stores the PID for an identity and kind.
func (c *PidCacheValue) Set(identity string, kind string, pid *actor.PID) {
	k := key(identity, kind)
	c.cache.Set(k, pid)
}

// RemoveByValue removes an entry only if its current PID equals pid.
func (c *PidCacheValue) RemoveByValue(identity string, kind string, pid *actor.PID) {
	k := key(identity, kind)

	c.cache.RemoveCb(k, func(_ string, v interface{}, exists bool) bool {
		if !exists {
			return false
		}

		existing, _ := v.(*actor.PID)

		return existing.Equal(pid)
	})
}

// Remove deletes the entry for an identity and kind.
func (c *PidCacheValue) Remove(identity string, kind string) {
	k := key(identity, kind)
	c.cache.Remove(k)
}

// RemoveByMember removes cached PIDs at the member's address.
func (c *PidCacheValue) RemoveByMember(member *Member) {
	if member == nil {
		return
	}
	addr := member.Address()

	for item := range c.cache.IterBuffered() {
		pid, _ := item.Val.(*actor.PID)
		if pid != nil && pid.Address == addr {
			// The snapshot may be stale; preserve a concurrently replaced PID.
			c.cache.RemoveCb(item.Key, func(_ string, value interface{}, exists bool) bool {
				return exists && value.(*actor.PID).Equal(pid)
			})
		}
	}
}
