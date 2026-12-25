package cluster

import (
	"github.com/asynkron/protoactor-go/actor"
)

// GrainContext adds virtual actor identity and cluster access to the actor context.
// Like actor.Context, it belongs to the actor's current message turn. Deferred
// replies must run through ReenterAfter to restore the original request's sender.
type GrainContext interface {
	actor.Context

	Identity() string
	Kind() string
	Cluster() *Cluster
}

var _ actor.Context = GrainContext(&grainContextImpl{})

type grainContextImpl struct {
	actor.Context
	ci      *ClusterIdentity
	cluster *Cluster
}

func (g grainContextImpl) Identity() string {
	return g.ci.Identity
}

func (g grainContextImpl) Kind() string {
	return g.ci.Kind
}

func (g grainContextImpl) Cluster() *Cluster {
	return g.cluster
}

// NewGrainContext wraps ctx with the activation's identity and owning cluster.
func NewGrainContext(ctx actor.Context, identity *ClusterIdentity, cluster *Cluster) GrainContext {
	return &grainContextImpl{
		Context: ctx,
		ci:      identity,
		cluster: cluster,
	}
}
