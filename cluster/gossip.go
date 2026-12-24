// Copyright (C) 2017 - 2024 Asynkton AB All rights reserved

package cluster

import (
	"github.com/asynkron/protoactor-go/cluster/gossip"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

// GossipState contains the latest values known for each cluster member.
type GossipState = gossip.GossipState

// GossipMemberState contains one member's values, indexed by key.
type GossipMemberState = gossip.GossipState_GossipMemberState

// GossipKeyValue records the origin's sequence number and the local arrival time.
type GossipKeyValue = gossip.GossipKeyValue

// LocalStateSender sends a pending delta to its intended recipient.
type LocalStateSender func(memberStateDelta *MemberStateDelta, member *Member)

// GossipStateStorer provides local access to gossip values.
type GossipStateStorer interface {
	GetState(key string) map[string]*GossipKeyValue
	SetState(key string, value proto.Message)
	SetMapState(stateKey string, mapKey string, value proto.Message)
	RemoveMapState(stateKey string, mapKey string)
	GetMapKeys(stateKey string) []string
	GetMapState(stateKey string, mapKey string) *anypb.Any
}

// GossipConsensusChecker registers and removes consensus checks.
type GossipConsensusChecker interface {
	AddConsensusCheck(id string, check *ConsensusCheck)
	RemoveConsensusCheck(id string)
}

// GossipCore exchanges state with other members of the current topology.
type GossipCore interface {
	UpdateClusterTopology(topology *ClusterTopology)
	ReceiveState(remoteState *GossipState) []*GossipUpdate
	SendState(sendStateToMember LocalStateSender)
	GetMemberStateDelta(targetMemberID string) *MemberStateDelta
}

// Gossip combines storage, consensus and state dissemination.
type Gossip interface {
	GossipStateStorer
	GossipConsensusChecker
	GossipCore
}
