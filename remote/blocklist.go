/*
	Copyright (C) 2017 - 2024 Asynkron.se <http://www.asynkron.se>
*/

package remote

import (
	"sync"
	"sync/atomic"

	"github.com/asynkron/gofun/set"
)

// BlockList keeps track of blocked cluster member IDs.
type BlockList struct {
	mu             sync.Mutex
	blockedMembers atomic.Pointer[set.ImmutableSet[string]]
}

// NewBlockList creates an empty BlockList.
func NewBlockList() *BlockList {
	bl := &BlockList{}
	bl.blockedMembers.Store(set.NewImmutable[string]())
	return bl
}

func (bl *BlockList) current() *set.ImmutableSet[string] {
	if bl == nil {
		return set.NewImmutable[string]()
	}
	if cur := bl.blockedMembers.Load(); cur != nil {
		return cur
	}
	return set.NewImmutable[string]()
}

// BlockedMembers returns the set of blocked member IDs.
func (bl *BlockList) BlockedMembers() set.Set[string] {
	return bl.current()
}

// Block adds the given memberID list to the BlockList.
func (bl *BlockList) Block(memberIDs ...string) {
	if bl == nil || len(memberIDs) == 0 {
		return
	}
	bl.mu.Lock()
	defer bl.mu.Unlock()

	cur := bl.current()
	bl.blockedMembers.Store(cur.AddRange(memberIDs...))
}

// IsBlocked returns true if the given memberID string has been
// ever added to the BlockList.
func (bl *BlockList) IsBlocked(memberID string) bool {
	return bl.current().Contains(memberID)
}

// Len returns the number of blocked members.
func (bl *BlockList) Len() int {
	return bl.current().Size()
}
