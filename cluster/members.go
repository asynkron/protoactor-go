package cluster

import "github.com/asynkron/gofun/set"

// MemberSet holds a sorted, read-only snapshot of cluster members.
type MemberSet struct {
	topologyHash uint64
	members      Members
	lookup       map[string]*Member
}

var emptyMemberSet = NewMemberSet(make(Members, 0))

// NewMemberSet indexes a copy of the supplied member slice by ID.
func NewMemberSet(members Members) *MemberSet {
	members = CopySortMembers(members)
	lookup := MembersToMap(members)
	ms := &MemberSet{
		topologyHash: TopologyHash(members),
		members:      members,
		lookup:       lookup,
	}

	return ms
}

// Len returns the number of members.
func (ms *MemberSet) Len() int {
	return len(ms.members)
}

// TopologyHash returns the provider snapshot's topology hash.
func (ms *MemberSet) TopologyHash() uint64 {
	return ms.topologyHash
}

// Members returns the sorted members. Callers must treat the slice as read-only.
func (ms *MemberSet) Members() Members {
	return ms.members
}

// ContainsID reports whether id belongs to the snapshot.
func (ms *MemberSet) ContainsID(id string) bool {
	_, ok := ms.lookup[id]

	return ok
}

// GetMemberById returns the member with the given ID, or nil.
func (ms *MemberSet) GetMemberById(id string) *Member {
	return ms.lookup[id]
}

// Except returns members absent from other.
func (ms *MemberSet) Except(other *MemberSet) *MemberSet {
	res := make(Members, 0)

	for _, m := range ms.members {
		if other.ContainsID(m.Id) {
			continue
		}

		res = append(res, m)
	}

	return NewMemberSet(res)
}

// ExceptIds returns a snapshot excluding the specified member IDs.
func (ms *MemberSet) ExceptIds(ids []string) *MemberSet {
	other := set.New(ids...)
	res := make(Members, 0)

	for _, m := range ms.members {
		if other.Contains(m.Id) {
			continue
		}

		res = append(res, m)
	}

	return NewMemberSet(res)
}

// Union combines two snapshots, preferring other for duplicate IDs.
func (ms *MemberSet) Union(other *MemberSet) *MemberSet {
	byID := make(map[string]*Member, 0)
	for _, m := range ms.members {
		byID[m.Id] = m
	}

	for _, m := range other.members {
		byID[m.Id] = m
	}

	res := make(Members, 0)

	for _, m := range byID {
		res = append(res, m)
	}

	return NewMemberSet(res)
}

// Equals reports whether the topology hashes agree.
func (ms *MemberSet) Equals(other *MemberSet) bool {
	return ms.topologyHash == other.topologyHash
}
