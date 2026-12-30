// Package cluster defines messages used by the cluster infrastructure.
package cluster

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

// GetGossipStateRequest queries the gossip actor for the state of a key.
type GetGossipStateRequest struct {
	GossipStateKey string
}

// NewGetGossipStateRequest creates a request for the given gossip state key.
func NewGetGossipStateRequest(key string) GetGossipStateRequest {
	request := GetGossipStateRequest{GossipStateKey: key}
	return request
}

// GetGossipStateResponse contains the gossip state values for a key.
type GetGossipStateResponse struct {
	State map[string]*GossipKeyValue
}

// NewGetGossipStateResponse creates a response containing the given state.
func NewGetGossipStateResponse(state map[string]*GossipKeyValue) GetGossipStateResponse {
	value := GetGossipStateResponse{
		State: state,
	}
	return value
}

// SetGossipState sets a value for a gossip state key.
type SetGossipState struct {
	GossipStateKey string
	Value          proto.Message
}

// SetGossipMapState sets an entry in a gossip map.
type SetGossipMapState struct {
	GossipStateKey string
	MapKey         string
	Value          proto.Message
}

// GetGossipMapStateRequest queries an entry in a gossip map.
type GetGossipMapStateRequest struct {
	GossipStateKey string
	MapKey         string
}

// GetGossipMapStateResponse contains the value of a gossip map entry.
type GetGossipMapStateResponse struct {
	Value *anypb.Any
}

// RemoveGossipMapState removes an entry from a gossip map.
type RemoveGossipMapState struct {
	GossipStateKey string
	MapKey         string
}

// GetGossipMapKeysRequest queries the keys in a gossip map.
type GetGossipMapKeysRequest struct {
	GossipStateKey string
}

// GetGossipMapKeysResponse contains the keys in a gossip map.
type GetGossipMapKeysResponse struct {
	MapKeys []string
}

// NewGossipStateKey creates a SetGossipState message for the given key and value.
func NewGossipStateKey(key string, value proto.Message) SetGossipState {
	statusKey := SetGossipState{
		GossipStateKey: key,
		Value:          value,
	}
	return statusKey
}

// SendGossipStateRequest requests dissemination of the gossip state.
type SendGossipStateRequest struct{}

// SendGossipStateResponse acknowledges a request to disseminate gossip state.
type SendGossipStateResponse struct{}

// SetGossipStateResponse acknowledges a request to set gossip state.
type SetGossipStateResponse struct{}

// AddConsensusCheck registers a consensus check with the gossip actor.
type AddConsensusCheck struct {
	ID    string
	Check *ConsensusCheck
}

// RemoveConsensusCheck instructs the gossip actor to remove a consensus check.
// Mimic .NET ReenterAfterCancellation on GossipActor
type RemoveConsensusCheck struct {
	ID string
}

// NewAddConsensusCheck creates a new AddConsensusCheck message.
func NewAddConsensusCheck(id string, check *ConsensusCheck) AddConsensusCheck {
	value := AddConsensusCheck{
		ID:    id,
		Check: check,
	}
	return value
}

// NewRemoveConsensusCheck creates a new RemoveConsensusCheck message.
func NewRemoveConsensusCheck(id string) RemoveConsensusCheck {
	value := RemoveConsensusCheck{
		ID: id,
	}
	return value
}
