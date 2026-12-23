package actor

// PIDSet is a set of PIDs backed by a slice and lookup map.
type PIDSet struct {
	pids   []*PID
	lookup map[pidKey]int
}

// pidKey is used as a key in the lookup map to avoid allocations.
type pidKey struct {
	address string
	id      string
}

func (p *PIDSet) key(pid *PID) pidKey {
	return pidKey{address: pid.Address, id: pid.Id}
}

// NewPIDSet returns a new PIDSet with the given pids.
func NewPIDSet(pids ...*PID) *PIDSet {
	p := &PIDSet{}
	for _, pid := range pids {
		p.Add(pid)
	}
	return p
}

func (p *PIDSet) ensureInit() {
	if p.lookup == nil {
		p.lookup = make(map[pidKey]int)
	}
}

func (p *PIDSet) indexOf(v *PID) int {
	if v == nil {
		return -1
	}
	if idx, ok := p.lookup[p.key(v)]; ok {
		return idx
	}

	return -1
}

// Contains reports whether v is present in the set.
func (p *PIDSet) Contains(v *PID) bool {
	if v == nil {
		return false
	}
	_, ok := p.lookup[p.key(v)]
	return ok
}

// Add adds the element v to the set.
func (p *PIDSet) Add(v *PID) {
	if v == nil {
		return
	}
	p.ensureInit()
	if p.Contains(v) {
		return
	}

	p.pids = append(p.pids, v)
	p.lookup[p.key(v)] = len(p.pids) - 1
}

// Remove removes v from the set and reports whether the element existed.
func (p *PIDSet) Remove(v *PID) bool {
	if v == nil {
		return false
	}
	p.ensureInit()
	i := p.indexOf(v)
	if i == -1 {
		return false
	}

	delete(p.lookup, p.key(v))
	if i < len(p.pids)-1 {
		lastPID := p.pids[len(p.pids)-1]

		p.pids[i] = lastPID
		p.lookup[p.key(lastPID)] = i
	}

	// The backing array outlives this removal; release the vacated reference.
	last := len(p.pids) - 1
	p.pids[last] = nil
	p.pids = p.pids[:last]

	return true
}

// Len returns the number of elements in the set.
func (p *PIDSet) Len() int {
	return len(p.pids)
}

// Clear removes all the elements in the set.
func (p *PIDSet) Clear() {
	clear(p.pids)
	p.pids = p.pids[:0]
	p.lookup = make(map[pidKey]int)
}

// Empty reports whether the set is empty.
func (p *PIDSet) Empty() bool {
	return p.Len() == 0
}

// Values returns all the elements of the set as a slice.
func (p *PIDSet) Values() []*PID {
	return p.pids
}

// ForEach invokes f for every element of the set.
func (p *PIDSet) ForEach(f func(i int, pid *PID)) {
	for i, pid := range p.pids {
		f(i, pid)
	}
}

// Get returns the PID at the specified index.
func (p *PIDSet) Get(index int) *PID {
	return p.pids[index]
}

// Clone creates a shallow copy of the PID set.
func (p *PIDSet) Clone() *PIDSet {
	return NewPIDSet(p.pids...)
}
