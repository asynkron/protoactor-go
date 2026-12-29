package cluster

// Rendezvous.go
// A revised FNV1A32 version of
// https://github.com/tysonmote/rendezvous/blob/master/rendezvous.go

import (
	"hash"
	"hash/fnv"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/collate"
)

type memberData struct {
	member     *Member
	hashBytes  []byte
	dotNetHash uint32
}

// Rendezvous implements rendezvous hashing for distributing identities across cluster members.
type Rendezvous struct {
	mutex            sync.RWMutex
	hasher           hash.Hash32
	hasherLock       sync.Mutex
	members          []*memberData
	dotNetCompatible bool
}

// NewRendezvous creates a new rendezvous hashing instance.
func NewRendezvous() *Rendezvous {
	return &Rendezvous{
		hasher:  fnv.New32a(),
		members: make([]*memberData, 0),
	}
}

// NewDotNetRendezvous creates a rendezvous router compatible with Proto.Cluster's
// PartitionActivatorLookup.
func NewDotNetRendezvous() *Rendezvous {
	return &Rendezvous{dotNetCompatible: true}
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
	if r.dotNetCompatible {
		return r.dotNetOwner(ci)
	}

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

func (r *Rendezvous) dotNetOwner(identity *ClusterIdentity) *Member {
	identityHash := dotNetMurmurHash2([]byte(identity.Identity))
	var lastHost, owner *Member
	var best uint32
	hosts := 0
	for _, node := range r.members {
		if !node.member.HasKind(identity.Kind) {
			continue
		}
		hosts++
		lastHost = node.member
		if score := node.dotNetHash ^ identityHash; score > best {
			best, owner = score, node.member
		}
	}
	// The .NET selector returns the only host even if its score is zero.
	if hosts == 1 {
		return lastHost
	}
	return owner
}

// GetByIdentity parses a combined kind/identity string and returns the member address.
// It splits at the first slash, preserving any slashes in the identity suffix.
// If the slash is missing or no member hosts the kind, it returns an empty string.
func (r *Rendezvous) GetByIdentity(identity string) string {
	kind, key, found := strings.Cut(identity, "/")
	if !found {
		return ""
	}

	return r.GetByClusterIdentity(&ClusterIdentity{
		Kind:     kind,
		Identity: key,
	})
}

// UpdateMembers replaces the internal member list used for hashing.
func (r *Rendezvous) UpdateMembers(members Members) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	memberSet := members.ToSet()
	r.members = make([]*memberData, 0)

	for _, member := range memberSet.Members() {
		addressBytes := []byte(member.Address())
		node := &memberData{member: member, hashBytes: addressBytes}
		if r.dotNetCompatible {
			node.dotNetHash = dotNetMurmurHash2(addressBytes)
		}
		r.members = append(r.members, node)
	}
	if r.dotNetCompatible {
		order := dotNetCollators.Get().(*collate.Collator)
		slices.SortStableFunc(r.members, func(a, b *memberData) int {
			return order.Compare(a.hashBytes, b.hashBytes)
		})
		dotNetCollators.Put(order)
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
