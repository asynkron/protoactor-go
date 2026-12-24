package cluster

import "sync/atomic"

// SimpleRoundRobin rotates requests among the members of a strategy.
type SimpleRoundRobin struct {
	index    atomic.Uint64
	strategy MemberStrategy
}

// NewSimpleRoundRobin creates a selector for the supplied strategy.
func NewSimpleRoundRobin(strategy MemberStrategy) *SimpleRoundRobin {
	return &SimpleRoundRobin{strategy: strategy}
}

// GetByRoundRobin returns the next member's address, or "" for an empty set.
func (r *SimpleRoundRobin) GetByRoundRobin() string {
	members := r.strategy.GetAllMembers()
	switch len(members) {
	case 0:
		return ""
	case 1:
		return members[0].Address()
	default:
		// Take the remainder before indexing, even on a 32-bit system.
		return members[r.index.Add(1)%uint64(len(members))].Address()
	}
}
