// Copyright (C) 2017 - 2024 Asynkron AB All rights reserved

package cluster

// GossipUpdater evaluates consensus against the current gossip state and active members.
type GossipUpdater func(*GossipState, map[string]empty)

// ConsensusCheck associates a callback with the gossip keys that affect it.
type ConsensusCheck struct {
	affectedKeys []string
	check        GossipUpdater
}

// NewConsensusCheck creates a check for the supplied gossip keys.
func NewConsensusCheck(affectedKeys []string, check GossipUpdater) ConsensusCheck {
	consensusCheck := ConsensusCheck{
		affectedKeys: append([]string(nil), affectedKeys...),
		check:        check,
	}

	return consensusCheck
}

// ConsensusChecks indexes consensus registrations by identity and gossip key.
type ConsensusChecks struct {
	checks                 map[string]*ConsensusCheck
	affectedKeysByStateKey map[string]map[string]empty
}

// NewConsensusChecks creates an empty consensus registry.
func NewConsensusChecks() *ConsensusChecks {
	checks := ConsensusChecks{
		checks:                 make(map[string]*ConsensusCheck),
		affectedKeysByStateKey: make(map[string]map[string]empty),
	}

	return &checks
}

// GetByUpdatedKey returns the checks affected by a gossip key.
func (cc *ConsensusChecks) GetByUpdatedKey(key string) []*ConsensusCheck {
	var result []*ConsensusCheck
	if _, ok := cc.affectedKeysByStateKey[key]; !ok {
		return result
	}

	for id := range cc.affectedKeysByStateKey[key] {
		if check, ok := cc.checks[id]; ok {
			result = append(result, check)
		}
	}

	return result
}

// GetByUpdatedKeys returns each affected check once, even if several keys match.
func (cc *ConsensusChecks) GetByUpdatedKeys(keys []string) []*ConsensusCheck {
	var result []*ConsensusCheck

	temporaryIDs := make(map[string]empty)

	for _, key := range keys {
		if _, ok := cc.affectedKeysByStateKey[key]; !ok {
			continue
		}

		for id := range cc.affectedKeysByStateKey[key] {
			if check, ok := cc.checks[id]; ok {
				if _, ok := temporaryIDs[id]; !ok {
					temporaryIDs[id] = empty{}

					result = append(result, check)
				}
			}
		}
	}

	return result
}

// Add registers a check, replacing any previous registration with the same ID.
func (cc *ConsensusChecks) Add(id string, check *ConsensusCheck) {
	cc.Remove(id)
	cc.checks[id] = check
	cc.registerAffectedKeys(id, check.affectedKeys)
}

// Remove removes the given ConsensusCheck identity from the storage and
// removes its affected by keys index if needed after cleaning.
func (cc *ConsensusChecks) Remove(id string) {
	if _, ok := cc.checks[id]; ok {
		cc.unregisterAffectedKeys(id)
		delete(cc.checks, id)
	}
}

func (cc *ConsensusChecks) registerAffectedKeys(id string, keys []string) {
	for _, key := range keys {
		if _, ok := cc.affectedKeysByStateKey[key]; ok {
			cc.affectedKeysByStateKey[key][id] = empty{}
		} else {
			cc.affectedKeysByStateKey[key] = map[string]empty{id: {}}
		}
	}
}

func (cc *ConsensusChecks) unregisterAffectedKeys(id string) {
	for _, key := range cc.checks[id].affectedKeys {
		ids := cc.affectedKeysByStateKey[key]
		delete(ids, id)
		if len(ids) == 0 {
			delete(cc.affectedKeysByStateKey, key)
		}
	}
}
