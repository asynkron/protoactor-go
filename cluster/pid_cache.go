package cluster

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

type pidCacheKey struct {
	identity string
	kind     string
}

// PidCacheValue stores actor PIDs for quick lookups.
type PidCacheValue struct {
	mu    sync.RWMutex
	cache map[pidCacheKey]*actor.PID
}

// NewPidCache constructs a new PID cache.
func NewPidCache() *PidCacheValue {
	return &PidCacheValue{
		cache: make(map[pidCacheKey]*actor.PID),
	}
}

func (c *PidCacheValue) Get(identity string, kind string) (*actor.PID, bool) {
	c.mu.RLock()
	pid, ok := c.cache[pidCacheKey{identity: identity, kind: kind}]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return pid, true
}

func (c *PidCacheValue) Set(identity string, kind string, pid *actor.PID) {
	c.mu.Lock()
	c.cache[pidCacheKey{identity: identity, kind: kind}] = pid
	c.mu.Unlock()
}

func (c *PidCacheValue) RemoveByValue(identity string, kind string, pid *actor.PID) {
	k := pidCacheKey{identity: identity, kind: kind}
	c.mu.Lock()
	if existing, exists := c.cache[k]; exists && existing.Equal(pid) {
		delete(c.cache, k)
	}
	c.mu.Unlock()
}

func (c *PidCacheValue) Remove(identity string, kind string) {
	c.mu.Lock()
	delete(c.cache, pidCacheKey{identity: identity, kind: kind})
	c.mu.Unlock()
}

func (c *PidCacheValue) RemoveByMember(member *Member) {
	if member == nil {
		return
	}
	addr := member.Address()

	c.mu.Lock()
	for k, pid := range c.cache {
		if pid != nil && pid.Address == addr {
			delete(c.cache, k)
		}
	}
	c.mu.Unlock()
}
