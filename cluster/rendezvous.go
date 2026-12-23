package cluster

// Rendezvous.go
// A revised FNV1A32 version of
// https://github.com/tysonmote/rendezvous/blob/master/rendezvous.go

import (
	"hash"
	"hash/fnv"
	"strings"
	"sync"
)

type memberData struct {
	member    *Member
	hashBytes []byte
}

// Rendezvous implements rendezvous hashing for distributing identities across cluster members.
type Rendezvous struct {
	mutex      sync.RWMutex
	hasher     hash.Hash32
	hasherLock sync.Mutex
	members    []*memberData
}

// NewRendezvous creates a new rendezvous hashing instance.
func NewRendezvous() *Rendezvous {
	return &Rendezvous{
		hasher:  fnv.New32a(),
		members: make([]*memberData, 0),
	}
}

// GetByClusterIdentity returns the member address responsible for the given identity.
func (r *Rendezvous) GetByClusterIdentity(ci *ClusterIdentity) string {
	if owner := r.GetMemberByClusterIdentity(ci); owner != nil {
		return owner.Address()
	}
	return ""
}

// GetMemberByClusterIdentity returns the owning member from this routing
// snapshot, or nil if no member hosts the kind. Treat the result as read-only.
func (r *Rendezvous) GetMemberByClusterIdentity(ci *ClusterIdentity) *Member {
	if ci == nil {
		return nil
	}
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	var owner *memberData
	var key []byte
	var best uint32
	for _, node := range r.members {
		if !node.member.HasKind(ci.Kind) {
			continue
		}
		if owner == nil {
			owner = node
			continue
		}
		// Avoid hashing or allocating a candidate slice for a single owner.
		if key == nil {
			key = []byte(ci.Identity)
			best = r.hash(owner.hashBytes, key)
		}
		if score := r.hash(node.hashBytes, key); score > best {
			best, owner = score, node
		}
	}
	if owner == nil {
		return nil
	}
	return owner.member
}

// GetByIdentity parses a combined kind/identity string and returns the member address.
func (r *Rendezvous) GetByIdentity(identity string) string {
	parts := strings.SplitN(identity, "/", 2)

	return r.GetByClusterIdentity(&ClusterIdentity{
		Kind:     parts[0],
		Identity: parts[1],
	})
}

// UpdateMembers replaces the internal member list used for hashing.
func (r *Rendezvous) UpdateMembers(members Members) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	tmp := members.ToSet()
	r.members = make([]*memberData, 0)

	for _, m := range tmp.Members() {
		keyBytes := []byte(m.Address()) // TODO: should be utf8 to match .net
		r.members = append(r.members, &memberData{
			member:    m,
			hashBytes: keyBytes,
		})
	}
}

func (r *Rendezvous) hash(node, key []byte) uint32 {
	r.hasherLock.Lock()
	defer r.hasherLock.Unlock()

	r.hasher.Reset()
	r.hasher.Write(key)
	r.hasher.Write(node)
	return r.hasher.Sum32()
}
