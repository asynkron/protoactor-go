package cluster

import "sync/atomic"

type SimpleRoundRobin struct {
	val atomic.Uint64
	m   MemberStrategy
}

func NewSimpleRoundRobin(memberStrategy MemberStrategy) *SimpleRoundRobin {
	return &SimpleRoundRobin{m: memberStrategy}
}

func (r *SimpleRoundRobin) GetByRoundRobin() string {
	members := r.m.GetAllMembers()
	l := len(members)
	if l == 0 {
		return ""
	}
	if l == 1 {
		return members[0].Address()
	}
	nv := r.val.Add(1)
	return members[int(nv%uint64(l))].Address()
}
