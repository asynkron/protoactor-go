// Package disthash implements a distributed hash-based identity lookup.
package disthash

import (
	"context"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
)

// IdentityLookup resolves cluster identities to actor PIDs using a partition manager.
type IdentityLookup struct {
	partitionManager *Manager
	dotNetCompatible bool
}

// Get returns the PID for the given cluster identity if it exists.
func (p *IdentityLookup) Get(clusterIdentity *cluster.ClusterIdentity) *actor.PID {
	if p.partitionManager == nil {
		return nil
	}
	return p.partitionManager.Get(clusterIdentity)
}

// GetWithContext resolves a cluster identity and stops waiting when ctx ends.
func (p *IdentityLookup) GetWithContext(ctx context.Context, identity *cluster.ClusterIdentity) *actor.PID {
	if p.partitionManager == nil {
		return nil
	}
	return p.partitionManager.getWithContext(ctx, identity)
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
func (p *IdentityLookup) Setup(node *cluster.Cluster, _ []string, _ bool) {
	p.partitionManager = newPartitionManager(node)
	if p.dotNetCompatible {
		p.partitionManager.activatorName = "$partition-activator"
		p.partitionManager.newRouting = cluster.NewDotNetRendezvous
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

// NewDotNetCompatible matches Proto.Cluster's PartitionActivatorLookup actor
// name and placement algorithm. Configure every Go member in a mixed cluster
// to use this constructor.
func NewDotNetCompatible() cluster.IdentityLookup {
	return &IdentityLookup{dotNetCompatible: true}
}
