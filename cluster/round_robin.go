package cluster

import "sync/atomic"

// SimpleRoundRobin selects member addresses using an atomic round-robin counter.
type SimpleRoundRobin struct {
	counter  uint32
	strategy MemberStrategy
}

// NewSimpleRoundRobin creates a selector for the given member strategy.
func NewSimpleRoundRobin(memberStrategy MemberStrategy) *SimpleRoundRobin {
	return &SimpleRoundRobin{strategy: memberStrategy}
}

// GetByRoundRobin returns the next member address, or an empty string if no members exist.
func (r *SimpleRoundRobin) GetByRoundRobin() string {
	members := r.strategy.GetAllMembers()
	memberCount := len(members)
	if memberCount == 0 {
		return ""
	}
	if memberCount == 1 {
		return members[0].Address()
	}
	next := atomic.AddUint32(&r.counter, 1)
	// Keep the remainder unsigned so counter wrap is safe even on 32-bit hosts.
	return members[uint(next)%uint(memberCount)].Address()
}
