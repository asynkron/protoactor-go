// Package disthash implements a distributed hash-based identity lookup.
package disthash

import (
	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
)

// IdentityLookup resolves cluster identities to actor PIDs using a partition manager.
type IdentityLookup struct {
	partitionManager *Manager
	activatorName    string
}

// Get returns the PID for the given cluster identity if it exists.
func (p *IdentityLookup) Get(clusterIdentity *cluster.ClusterIdentity) *actor.PID {
	if p.partitionManager == nil {
		return nil
	}
	return p.partitionManager.Get(clusterIdentity)
}

// RemovePid removes a PID from the cluster identity registry.
func (p *IdentityLookup) RemovePid(clusterIdentity *cluster.ClusterIdentity, pid *actor.PID) {
	if p.partitionManager == nil || clusterIdentity == nil || pid == nil {
		return
	}
	activationTerminated := &cluster.ActivationTerminated{
		Pid:             pid,
		ClusterIdentity: clusterIdentity,
	}
	p.partitionManager.cluster.MemberList.BroadcastEvent(activationTerminated, true)
}

// Setup initializes the identity lookup for the given cluster.
func (p *IdentityLookup) Setup(cluster *cluster.Cluster, _ []string, _ bool) {
	p.partitionManager = newPartitionManager(cluster)
	if p.activatorName != "" {
		p.partitionManager.activatorName = p.activatorName
	}
	p.partitionManager.Start()
}

// Shutdown stops the underlying partition manager.
func (p *IdentityLookup) Shutdown() {
	if p.partitionManager != nil {
		p.partitionManager.Stop()
	}
}

// New creates a new distributed hash identity lookup implementation.
func New() cluster.IdentityLookup {
	return &IdentityLookup{}
}

// NewDotNetCompatible creates a lookup using the actor name expected by
// Proto.Cluster's PartitionActivatorLookup. Use this constructor on all Go
// peers and configure one hosting member per kind. Placement agreement for
// kinds with multiple hosts is outside this mode's compatibility guarantee.
func NewDotNetCompatible() cluster.IdentityLookup {
	return &IdentityLookup{activatorName: "$partition-activator"}
}
