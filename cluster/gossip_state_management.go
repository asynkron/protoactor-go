package cluster

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

// convenience type alias

func ensureEntryExists(memberState *GossipMemberState, key string) *GossipKeyValue {
	if memberState.Values == nil {
		memberState.Values = make(map[string]*GossipKeyValue)
	}
	value, ok := memberState.Values[key]
	if ok && value != nil {
		return value
	}

	value = &GossipKeyValue{}
	memberState.Values[key] = value

	return value
}

// returns back the GossipMemberState registered in the given GossipState
// under the given memberID key, if the key doesn't exists yet it is created
func ensureMemberStateExists(state *GossipState, memberID string) *GossipMemberState {
	if state.Members == nil {
		state.Members = make(map[string]*GossipMemberState)
	}
	memberState, ok := state.Members[memberID]
	if ok && memberState != nil {
		if memberState.Values == nil {
			memberState.Values = make(map[string]*GossipKeyValue)
		}
		return memberState
	}

	memberState = &GossipMemberState{Values: make(map[string]*GossipKeyValue)}
	state.Members[memberID] = memberState

	return memberState
}

// sets the given key with the given value in the given gossip state and returns sequenceNo + 1
func setKey(state *GossipState, key string, value proto.Message, memberID string, sequenceNo int64) int64 {
	// if entry does not exists, add it
	memberState := ensureMemberStateExists(state, memberID)
	entry := ensureEntryExists(memberState, key)
	entry.LocalTimestampUnixMilliseconds = time.Now().UnixMilli()

	sequenceNo++
	entry.SequenceNumber = sequenceNo

	a, _ := anypb.New(value)
	entry.Value = a

	return sequenceNo
}

// merges the local and the incoming remote states into a new state and returns updates.
// Entries belonging to myID or rejected by allowMember are ignored to prevent state spoofing.
func mergeState(localState *GossipState, remoteState *GossipState, myID string, allowMember func(string) bool) ([]*GossipUpdate, *GossipState, map[string]empty) {
	// make a copy of the localState (we do not want to modify localState just yet)
	mergedState := &GossipState{Members: make(map[string]*GossipMemberState)}
	if localState != nil {
		for id, member := range localState.Members {
			if member != nil {
				mergedState.Members[id] = member
			}
		}
	}

	var updates []*GossipUpdate
	updatedKeys := make(map[string]empty)
	if remoteState == nil || len(remoteState.Members) == 0 {
		return updates, mergedState, updatedKeys
	}

	now := time.Now().UnixMilli()
	for memberID, remoteMemberState := range remoteState.Members {
		if memberID == "" || memberID == myID || remoteMemberState == nil || len(remoteMemberState.Values) == 0 {
			continue
		}
		if allowMember != nil && !allowMember(memberID) {
			continue
		}

		if existing, ok := mergedState.Members[memberID]; !ok || existing == nil {
			clonedValues := make(map[string]*GossipKeyValue, len(remoteMemberState.Values))
			for key, entry := range remoteMemberState.Values {
				if entry == nil {
					continue
				}
				entryCopy := &GossipKeyValue{
					SequenceNumber:                 entry.SequenceNumber,
					Value:                          entry.Value,
					LocalTimestampUnixMilliseconds: now,
				}
				clonedValues[key] = entryCopy
				updates = append(updates, &GossipUpdate{
					MemberID:  memberID,
					Key:       key,
					Value:     entryCopy.Value,
					SeqNumber: entryCopy.SequenceNumber,
				})
				updatedKeys[key] = empty{}
			}
			if len(clonedValues) > 0 {
				mergedState.Members[memberID] = &GossipMemberState{Values: clonedValues}
			}
			continue
		}

		// this entry exists in both mergedState and remoteState, we should merge them
		newMemberState := mergedState.Members[memberID]
		if newMemberState.Values == nil {
			newMemberState.Values = make(map[string]*GossipKeyValue)
		}
		for key, remoteValue := range remoteMemberState.Values {
			if remoteValue == nil {
				continue
			}

			// this entry does not exist in newMemberState, just copy it
			existingValue, ok := newMemberState.Values[key]
			if !ok || existingValue == nil {
				entryCopy := &GossipKeyValue{
					SequenceNumber:                 remoteValue.SequenceNumber,
					Value:                          remoteValue.Value,
					LocalTimestampUnixMilliseconds: now,
				}
				newMemberState.Values[key] = entryCopy
				updates = append(updates, &GossipUpdate{
					MemberID:  memberID,
					Key:       key,
					Value:     entryCopy.Value,
					SeqNumber: entryCopy.SequenceNumber,
				})
				updatedKeys[key] = empty{}
				continue
			}

			// remote value is older, ignore
			if remoteValue.SequenceNumber <= existingValue.SequenceNumber {
				continue
			}

			// replace the existing value
			entryCopy := &GossipKeyValue{
				SequenceNumber:                 remoteValue.SequenceNumber,
				Value:                          remoteValue.Value,
				LocalTimestampUnixMilliseconds: now,
			}
			newMemberState.Values[key] = entryCopy
			updates = append(updates, &GossipUpdate{
				MemberID:  memberID,
				Key:       key,
				Value:     entryCopy.Value,
				SeqNumber: entryCopy.SequenceNumber,
			})
			updatedKeys[key] = empty{}
		}
	}
	return updates, mergedState, updatedKeys
}
