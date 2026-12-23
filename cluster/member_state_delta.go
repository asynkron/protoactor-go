// Copyright (C) 2017 - 2024 Asynkron AB All rights reserved

package cluster

// MemberStateDelta contains the changes awaiting one recipient's acknowledgement.
// Call CommitOffsets only after successful delivery.
type MemberStateDelta struct {
	TargetMemberID string
	HasState       bool
	State          *GossipState
	CommitOffsets  func()
}
