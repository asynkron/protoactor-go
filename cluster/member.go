package cluster

import (
	"encoding/binary"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Members is a collection of cluster members.
type Members []*Member

// ToSet returns a membership snapshot indexed by ID.
func (m *Members) ToSet() *MemberSet {
	return NewMemberSet(*m)
}

// HasKind reports whether the member supports the given actor kind.
func (m *Member) HasKind(kind string) bool {
	for _, k := range m.Kinds {
		if k == kind {
			return true
		}
	}

	return false
}

// Address returns the member's host and port.
func (m *Member) Address() string {
	return m.Host + ":" + strconv.FormatInt(int64(m.Port), 10)
}

// TopologyHash matches Proto.Cluster.Member.TopologyHash. The hash is
// independent of provider order and leaves the caller's slice unchanged.
func TopologyHash(members Members) uint64 {
	if len(members) == 0 {
		return 0
	}
	if len(members) == 1 {
		return uint64(topologyHash([]byte(members[0].GetId())))
	}

	ids := make([]string, len(members))
	for i, member := range members {
		ids[i] = member.GetId()
	}
	// .NET uses OrderBy on strings, so "a" precedes "B". Keep this
	// collation separate from the byte ordering used by routing strategies.
	order := topologyCollators.Get().(*collate.Collator)
	slices.SortStableFunc(ids, order.CompareString)
	topologyCollators.Put(order)
	return uint64(topologyHash([]byte(strings.Join(ids, ""))))
}

// Collators retain scratch buffers and must not be shared concurrently.
var topologyCollators = sync.Pool{
	New: func() any { return collate.New(language.Und) },
}

// Proto.Actor's MurmurHash2 uses this seed, little-endian words, and a
// special zero result for an empty cluster. The calculation wraps at 32 bits.
func topologyHash(key []byte) uint32 {
	if len(key) == 0 {
		return 0
	}
	const m = 0x5bd1e995
	h := 0xc58f1a7a ^ uint32(len(key))
	for len(key) >= 4 {
		k := binary.LittleEndian.Uint32(key) * m
		k ^= k >> 24
		h = (h * m) ^ (k * m)
		key = key[4:]
	}
	switch len(key) {
	case 3:
		h ^= uint32(key[2]) << 16
		fallthrough
	case 2:
		h ^= uint32(key[1]) << 8
		fallthrough
	case 1:
		h ^= uint32(key[0])
		h *= m
	}
	h ^= h >> 13
	h *= m
	return h ^ (h >> 15)
}

// MembersToMap indexes the supplied members by ID.
func MembersToMap(members Members) map[string]*Member {
	byID := make(map[string]*Member, len(members))
	for _, m := range members {
		byID[m.Id] = m
	}

	return byID
}

// SortMembers sorts members by descending ID in place.
func SortMembers(members Members) {
	sort.Slice(members, func(i, j int) bool {
		addrI := members[i].Id
		addrJ := members[j].Id

		return strings.Compare(addrI, addrJ) > 0
	})
}

// CopySortMembers returns a copy in descending ID order.
func CopySortMembers(members Members) Members {
	tmp := append(make(Members, 0, len(members)), members...)
	SortMembers(tmp)

	return tmp
}
