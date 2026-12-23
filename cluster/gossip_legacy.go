package cluster

import (
	"slices"
	"strings"

	"github.com/twmb/murmur3"
	"google.golang.org/protobuf/types/known/anypb"
)

// The original Go implementation used unprefixed keys and a different PID.
// Translate only at the legacy transport boundary, leaving user keys intact.
const legacyGossipActorName = "gossip"

var legacyGossipKeys = map[string]string{
	TopologyKey: "topology", HeartbeatKey: "heartbeat", GracefullyLeftKey: "left",
}

var currentGossipKeys = map[string]string{
	"topology": TopologyKey, "heartbeat": HeartbeatKey, "left": GracefullyLeftKey,
}

func translateGossipKeys(state *GossipState, names map[string]string) *GossipState {
	result := &GossipState{Members: make(GossipMemberStates, len(state.Members))}
	for id, member := range state.Members {
		if member == nil {
			continue
		}
		values := make(GossipKeyValues, len(member.Values))
		for key, value := range member.Values {
			if renamed, ok := names[key]; ok {
				if key == TopologyKey || renamed == TopologyKey {
					value = translateTopologyHash(value, key == TopologyKey)
				}
				key = renamed
			}
			if previous := values[key]; previous == nil || previous.SequenceNumber < value.GetSequenceNumber() {
				values[key] = value
			}
		}
		result.Members[id] = &GossipMemberState{Values: values}
	}
	return result
}

// Older Go members use Murmur3 over byte-sorted IDs. Recompute the hash
// from the advertised snapshot for the recipient without changing the
// sender's value, sequence number or the local consensus state.
func translateTopologyHash(value *GossipKeyValue, toLegacy bool) *GossipKeyValue {
	var snapshot ClusterTopology
	if value.GetValue() == nil || value.Value.UnmarshalTo(&snapshot) != nil {
		return value
	}
	if toLegacy {
		ids := make([]string, len(snapshot.Members))
		for i, member := range snapshot.Members {
			ids[i] = member.GetId()
		}
		slices.Sort(ids)
		snapshot.TopologyHash = murmur3.Sum64([]byte(strings.Join(ids, "")))
	} else {
		snapshot.TopologyHash = TopologyHash(snapshot.Members)
	}
	payload, err := anypb.New(&snapshot)
	if err != nil {
		return value
	}
	return &GossipKeyValue{
		SequenceNumber:                 value.SequenceNumber,
		LocalTimestampUnixMilliseconds: value.LocalTimestampUnixMilliseconds,
		Value:                          payload,
	}
}
