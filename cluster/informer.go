// Copyright (C) 2017 - 2024 Asynkron AB All rights reserved

package cluster

import (
	"log/slog"
	"math/rand"

	"github.com/asynkron/gofun/set"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

const (
	// TopologyKey identifies the provider snapshot in gossip state.
	TopologyKey = "cluster:topology"
	// HeartbeatKey identifies the latest heartbeat of a member.
	HeartbeatKey = "cluster:heartbeat"
	// GracefullyLeftKey announces a planned departure.
	GracefullyLeftKey = "cluster:left"
)

// Provider IDs may contain dots. Keep both parts distinct in the offset map.
type watermarkKey struct {
	targetMemberID string
	memberID       string
}

type pendingOffset struct {
	memberID string
	sequence int64
}

// Informer tracks gossip values and per-recipient acknowledgements for one actor.
type Informer struct {
	myID              string
	systemID          string
	localSeqNumber    int64
	state             *GossipState
	committedOffsets  map[watermarkKey]int64
	activeMemberIDs   map[string]empty
	topologyVersion   uint64
	otherMembers      []*Member
	consensusChecks   *ConsensusChecks
	getBlockedMembers func() set.Set[string]
	gossipFanOut      int
	gossipMaxSend     int
	logger            *slog.Logger
}

// makes sure Informer complies with the Gossip interface
var _ Gossip = (*Informer)(nil)

// Creates a new Informer value with the given properties and returns
// back a pointer to its memory location in the heap
func newInformer(myID string, getBlockedMembers func() set.Set[string], fanOut int, maxSend int, logger *slog.Logger) *Informer {
	informer := Informer{
		myID:     myID,
		systemID: myID,
		state: &GossipState{
			Members: map[string]*GossipMemberState{},
		},
		committedOffsets:  map[watermarkKey]int64{},
		activeMemberIDs:   map[string]empty{},
		otherMembers:      []*Member{},
		consensusChecks:   NewConsensusChecks(),
		getBlockedMembers: getBlockedMembers,
		gossipFanOut:      fanOut,
		gossipMaxSend:     maxSend,
		logger:            logger,
	}
	return &informer
}

func (inf *Informer) blocked() set.Set[string] {
	if inf.getBlockedMembers != nil {
		if blocked := inf.getBlockedMembers(); blocked != nil {
			return blocked
		}
	}
	return set.NewImmutable[string]()
}

func (inf *Informer) setLocalMemberID(id string) {
	if id == "" || id == inf.myID {
		return
	}
	// The provider can publish its first snapshot after local writes.
	local := inf.state.Members[inf.myID]
	delete(inf.state.Members, inf.myID)
	delete(inf.state.Members, id)
	if local != nil {
		inf.state.Members[id] = local
	}
	inf.myID = id
	clear(inf.committedOffsets)
}

// UpdateClusterTopology replaces the active members and publishes local topology state.
func (inf *Informer) UpdateClusterTopology(topology *ClusterTopology) {
	if topology == nil {
		return
	}
	others := make(Members, 0, len(topology.Members))
	active := make(map[string]empty, len(topology.Members))
	blocked := inf.blocked()
	for _, member := range topology.Members {
		if member == nil || member.Id == "" || blocked.Contains(member.Id) {
			continue
		}
		active[member.Id] = empty{}
		if member.Id != inf.myID && member.Id != inf.systemID {
			others = append(others, member)
		}
	}
	inf.otherMembers = others
	inf.activeMemberIDs = active
	inf.topologyVersion++
	for id := range inf.state.Members {
		if _, ok := active[id]; !ok && id != inf.myID {
			delete(inf.state.Members, id)
		}
	}
	for key := range inf.committedOffsets {
		_, target := active[key.targetMemberID]
		_, origin := active[key.memberID]
		if !target || !origin {
			delete(inf.committedOffsets, key)
		}
	}

	// Joined and Left describe a local transition. Only the resulting
	// snapshot and block list are meaningful to the other members.
	snapshot := &ClusterTopology{TopologyHash: topology.TopologyHash, Members: topology.Members, Blocked: topology.Blocked}
	inf.localSeqNumber = setKey(inf.state, TopologyKey, snapshot, inf.myID, inf.localSeqNumber)
	// Membership changes affect every consensus value, including keys whose
	// values have not changed since a member joined or left.
	for _, check := range inf.consensusChecks.checks {
		check.check(inf.state, inf.activeMemberIDs)
	}
}

// SetState updates a local gossip value and evaluates affected consensus checks.
func (inf *Informer) SetState(key string, message proto.Message) {
	inf.localSeqNumber = setKey(inf.state, key, message, inf.myID, inf.localSeqNumber)

	inf.checkConsensusKey(key)
}

// SendState sends local state to remote informers chosen randomly
// from the slice of other members known by this informer until gossipFanOut
// number of sent has been reached
func (inf *Informer) SendState(sendStateToMember LocalStateSender) {
	inf.purgeBlockedMembers()
	// The actor owns this slice. Randomize it in place using Go's concurrent-safe source.
	otherMembers := inf.otherMembers
	for _, member := range otherMembers {
		ensureMemberStateExists(inf.state, member.Id)
	}
	rand.Shuffle(len(otherMembers), func(i, j int) {
		otherMembers[i], otherMembers[j] = otherMembers[j], otherMembers[i]
	})

	fanOutCount := 0
	for _, member := range otherMembers {
		memberState := inf.GetMemberStateDelta(member.Id)
		if !memberState.HasState {
			// Nothing changed for this recipient.
			continue
		}

		// fire and forget, we handle results in ReenterAfter
		sendStateToMember(memberState, member)
		fanOutCount++

		// we reached our limit, break
		if fanOutCount >= inf.gossipFanOut {
			break
		}
	}
}

// GetMemberStateDelta prepares unacknowledged values for a recipient. Call
// CommitOffsets only after that recipient acknowledges the returned state.
func (inf *Informer) GetMemberStateDelta(targetMemberID string) *MemberStateDelta {
	state := &GossipState{}
	var pending []pendingOffset
	blocked := inf.blocked()
	add := func(id string, member *GossipMemberState) {
		if id == targetMemberID || member == nil || blocked.Contains(id) {
			return
		}
		watermark := inf.committedOffsets[watermarkKey{targetMemberID, id}]
		high := watermark
		var values map[string]*GossipKeyValue
		for key, value := range member.Values {
			if value == nil || value.Value == nil || value.SequenceNumber <= watermark {
				continue
			}
			if values == nil {
				values = make(map[string]*GossipKeyValue)
			}
			values[key] = value
			high = max(high, value.SequenceNumber)
		}
		if len(values) != 0 {
			if state.Members == nil {
				state.Members = make(map[string]*GossipMemberState)
			}
			state.Members[id] = &GossipMemberState{Values: values}
			pending = append(pending, pendingOffset{id, high})
		}
	}

	if !blocked.Contains(targetMemberID) {
		add(inf.myID, inf.state.Members[inf.myID])
		for id, member := range inf.state.Members {
			if inf.gossipMaxSend > 0 && len(pending) >= inf.gossipMaxSend {
				break
			}
			if id != inf.myID {
				add(id, member)
			}
		}
	}

	version := inf.topologyVersion
	return &MemberStateDelta{
		TargetMemberID: targetMemberID,
		HasState:       len(pending) != 0,
		State:          state,
		CommitOffsets: func() {
			// A delayed reply cannot restore a purged watermark, even if a
			// provider reused the member's ID after a restart.
			if inf.topologyVersion != version {
				return
			}
			blocked := inf.blocked()
			if blocked.Contains(targetMemberID) {
				return
			}
			for _, offset := range pending {
				key := watermarkKey{targetMemberID, offset.memberID}
				if !blocked.Contains(offset.memberID) && offset.sequence > inf.committedOffsets[key] {
					inf.committedOffsets[key] = offset.sequence
				}
			}
		},
	}
}

// purgeBlockedMembers removes both sides of each obsolete watermark. A late
// acknowledgement checks the current block list again before committing.
func (inf *Informer) purgeBlockedMembers() {
	blocked := inf.blocked()
	if blocked.Size() == 0 {
		return
	}
	for id := range inf.state.Members {
		if id != inf.myID && blocked.Contains(id) {
			delete(inf.state.Members, id)
			delete(inf.activeMemberIDs, id)
		}
	}
	for key := range inf.committedOffsets {
		if blocked.Contains(key.targetMemberID) || blocked.Contains(key.memberID) {
			delete(inf.committedOffsets, key)
		}
	}
	active := inf.otherMembers[:0]
	for _, member := range inf.otherMembers {
		if !blocked.Contains(member.Id) {
			active = append(active, member)
		}
	}
	clear(inf.otherMembers[len(active):])
	inf.otherMembers = active
}

// AddConsensusCheck registers a check and evaluates its initial state.
func (inf *Informer) AddConsensusCheck(id string, check *ConsensusCheck) {
	inf.consensusChecks.Add(id, check)

	// check when adding, if we are already consistent
	check.check(inf.state, inf.activeMemberIDs)
}

// RemoveConsensusCheck removes a registration and its key subscriptions.
func (inf *Informer) RemoveConsensusCheck(id string) {
	inf.consensusChecks.Remove(id)
}

// GetState retrieves this informer's current state for the given key.
// returns map containing each known member id and their value
func (inf *Informer) GetState(key string) map[string]*GossipKeyValue {
	entries := make(map[string]*GossipKeyValue)

	for memberID, memberState := range inf.state.Members {
		if value, ok := memberState.Values[key]; ok {
			entries[memberID] = value
		}
	}

	return entries
}

// ReceiveState merges newer remote values and evaluates affected consensus checks.
func (inf *Informer) ReceiveState(remoteState *GossipState) []*GossipUpdate {
	updates, updatedKeys := inf.mergeState(remoteState)
	if len(updates) == 0 {
		return nil
	}

	keys := make([]string, 0, len(updatedKeys))
	for k := range updatedKeys {
		keys = append(keys, k)
	}

	inf.CheckConsensus(keys...)
	return updates
}

// CheckConsensus evaluates each check affected by the given keys once.
func (inf *Informer) CheckConsensus(updatedKeys ...string) {
	for _, consensusCheck := range inf.consensusChecks.GetByUpdatedKeys(updatedKeys) {
		consensusCheck.check(inf.state, inf.activeMemberIDs)
	}
}

// runs checkers on key updates
func (inf *Informer) checkConsensusKey(updatedKey string) {
	for _, consensusCheck := range inf.consensusChecks.GetByUpdatedKey(updatedKey) {
		consensusCheck.check(inf.state, inf.activeMemberIDs)
	}
}

// SetMapState updates an entry in the local gossip map.
func (inf *Informer) SetMapState(stateKey string, mapKey string, value proto.Message) {
	gmap := inf.getGossipMap(stateKey)
	v, err := anypb.New(value)
	if err != nil {
		inf.logger.Error("Failed to create Any", slog.Any("error", err))
		return
	}

	// Decoding an empty protobuf map leaves it nil after the last removal.
	if gmap.Items == nil {
		gmap.Items = make(map[string]*anypb.Any)
	}
	gmap.Items[mapKey] = v

	inf.SetState(stateKey, gmap)
}

// GetMapState returns an entry from the local gossip map.
func (inf *Informer) GetMapState(stateKey string, mapKey string) *anypb.Any {
	gmap := inf.getGossipMap(stateKey)

	a := gmap.Items[mapKey]
	return a
}

// RemoveMapState deletes an entry from the local gossip map.
func (inf *Informer) RemoveMapState(stateKey string, mapKey string) {
	gmap := inf.getGossipMap(stateKey)

	delete(gmap.Items, mapKey)

	inf.SetState(stateKey, gmap)
}

// GetMapKeys returns the keys in the local gossip map.
func (inf *Informer) GetMapKeys(stateKey string) []string {
	gmap := inf.getGossipMap(stateKey)

	keys := make([]string, 0, len(gmap.Items))
	for k := range gmap.Items {
		keys = append(keys, k)
	}

	return keys
}

func (inf *Informer) getGossipMap(stateKey string) *GossipMap {
	gmap := &GossipMap{}
	local := inf.state.Members[inf.myID].GetValues()[stateKey]
	if value := local.GetValue(); value != nil {
		if err := value.UnmarshalTo(gmap); err != nil {
			inf.logger.Error("Failed to unmarshal GossipMap", slog.Any("error", err))
		}
	}
	return gmap
}
