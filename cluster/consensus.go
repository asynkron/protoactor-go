// Copyright (C) 2017 - 2024 Asynkron AB All rights reserved

package cluster

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// this data structure is used to host consensus check results, the
// contents are protected from data races as it embeds RWMutex.
type consensusResult struct {
	sync.Mutex

	consensus bool
	value     interface{}
}

// ConsensusHandler exposes the latest result of a registered consensus check.
type ConsensusHandler interface {
	GetID() string
	TryGetConsensus(context.Context) (interface{}, bool)
}

type gossipConsensusHandler struct {
	ID     string
	result *consensusResult
}

// NewGossipConsensusHandler creates a handler without an established consensus.
func NewGossipConsensusHandler() *gossipConsensusHandler {
	handler := gossipConsensusHandler{
		ID: uuid.New().String(),
		result: &consensusResult{
			consensus: false,
			value:     nil,
		},
	}

	return &handler
}

// GetID returns the registration identity of the handler.
func (hdl *gossipConsensusHandler) GetID() string { return hdl.ID }

// TryGetConsensus returns the current consensus value and whether it is valid.
func (hdl *gossipConsensusHandler) TryGetConsensus(context.Context) (interface{}, bool) {
	// wait until our result is available
	hdl.result.Lock()
	defer hdl.result.Unlock()

	return hdl.result.value, hdl.result.consensus
}

// TrySetConsensus publishes a consensus value synchronously.
func (hdl *gossipConsensusHandler) TrySetConsensus(consensus interface{}) {
	hdl.result.Lock()
	defer hdl.result.Unlock()
	hdl.result.value = consensus
	hdl.result.consensus = true
}

// TryResetConsensus invalidates and releases the previous consensus value.
func (hdl *gossipConsensusHandler) TryResetConsensus() {
	hdl.result.Lock()
	defer hdl.result.Unlock()
	hdl.result.value = nil
	hdl.result.consensus = false
}
