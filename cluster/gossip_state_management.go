package cluster

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

func ensureMemberStateExists(state *GossipState, memberID string) *GossipMemberState {
	member := state.Members[memberID]
	if member == nil {
		// Record when we first observed this member. A zero sequence
		// starts the local expiration clock without advertising a heartbeat.
		heartbeat, _ := anypb.New(&MemberHeartbeat{ActorStatistics: &ActorStatistics{}})
		member = &GossipMemberState{Values: map[string]*GossipKeyValue{
			HeartbeatKey: {Value: heartbeat, LocalTimestampUnixMilliseconds: time.Now().UnixMilli()},
		}}
		state.Members[memberID] = member
	}
	if member.Values == nil {
		member.Values = make(map[string]*GossipKeyValue)
	}
	return member
}

func setKey(state *GossipState, key string, value proto.Message, memberID string, sequenceNo int64) int64 {
	payload, err := anypb.New(value)
	if err != nil {
		return sequenceNo
	}
	// In-flight deltas and GetState responses may still reference the old entry.
	// Replace it instead of mutating the value under the transport serializer.
	sequenceNo++
	ensureMemberStateExists(state, memberID).Values[key] = &GossipKeyValue{
		SequenceNumber:                 sequenceNo,
		LocalTimestampUnixMilliseconds: time.Now().UnixMilli(),
		Value:                          payload,
	}
	return sequenceNo
}

// mergeState runs on the gossip actor. Only the actor owns the local maps.
// Never stamp a remote entry in place: the sender may still be using it.
func (inf *Informer) mergeState(remote *GossipState) ([]*GossipUpdate, map[string]empty) {
	if len(remote.GetMembers()) == 0 {
		return nil, nil
	}
	blocked := inf.blocked()
	var updates []*GossipUpdate
	updatedKeys := make(map[string]empty)
	now := time.Now().UnixMilli()
	for id, member := range remote.Members {
		if id == "" || id == inf.myID || id == inf.systemID || blocked.Contains(id) || member == nil {
			continue
		}
		local := inf.state.Members[id]
		for key, entry := range member.Values {
			if entry == nil || entry.Value == nil || entry.SequenceNumber <= 0 {
				continue
			}
			if local == nil || local.Values == nil {
				local = ensureMemberStateExists(inf.state, id)
			}
			if current := local.Values[key]; current != nil && entry.SequenceNumber <= current.SequenceNumber {
				continue
			}
			local.Values[key] = &GossipKeyValue{
				Value:                          entry.Value,
				SequenceNumber:                 entry.SequenceNumber,
				LocalTimestampUnixMilliseconds: now,
			}
			// Subscribers may retain or modify the event while the actor
			// forwards the stored value to other members.
			updates = append(updates, &GossipUpdate{
				MemberID: id, Key: key, Value: proto.CloneOf(entry.Value), SeqNumber: entry.SequenceNumber,
			})
			updatedKeys[key] = empty{}
		}
	}
	return updates, updatedKeys
}
