package disthash

import (
	"context"
	"log/slog"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	clustering "github.com/asynkron/protoactor-go/cluster"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// GrainMeta tracks the PID associated with a cluster identity.
type GrainMeta struct {
	ID  *clustering.ClusterIdentity
	PID *actor.PID
}

// activationKey keeps the two identity components separate, including slashes.
type activationKey struct {
	kind     string
	identity string
}

type placementActor struct {
	cluster          *clustering.Cluster
	partitionManager *Manager
	actors           map[activationKey]GrainMeta
	pidToKey         map[string]activationKey
}

func newPlacementActor(c *clustering.Cluster, pm *Manager) *placementActor {
	return &placementActor{
		cluster:          c,
		partitionManager: pm,
		actors:           map[activationKey]GrainMeta{},
		pidToKey:         map[string]activationKey{},
	}
}

// Receive handles activation, local routing updates, and child termination.
func (p *placementActor) Receive(ctx actor.Context) {
	switch msg := ctx.Message().(type) {
	case *actor.Started:
		ctx.Logger().Info("Placement actor started")
	case *actor.Stopping:
		ctx.Logger().Info("Placement actor stopping")
		p.onStopping(ctx)
	case *actor.Stopped:
		ctx.Logger().Info("Placement actor stopped")
	case *actor.Terminated:
		p.onTerminated(msg)
	case *clustering.ActivationRequest:
		p.onActivationRequest(msg, ctx)
	case localClusterTopology:
		p.onClusterTopology(msg.routing, ctx)
	case *clustering.ClusterTopology:
		ctx.Logger().Warn("PlacementActor ignored untrusted raw ClusterTopology message", slog.Any("sender", ctx.Sender()))
	default:
		ctx.Logger().Error("Invalid message", slog.Any("message", msg), slog.Any("sender", ctx.Sender()))
	}
}

func (p *placementActor) onTerminated(msg *actor.Terminated) {
	if msg == nil || msg.Who == nil {
		return
	}
	key, found := p.pidToKey[msg.Who.Id]
	if !found {
		// actor was not tracked; log and skip cleanup
		p.cluster.Logger().Warn("Terminated actor not found", slog.Any("pid", msg.Who))
		return
	}
	meta, ok := p.actors[key]
	if !ok || !meta.PID.Equal(msg.Who) {
		return
	}

	if clusterKind := p.cluster.GetClusterKind(meta.ID.Kind); clusterKind != nil {
		clusterKind.Dec()
	}

	p.updateVirtualActorsGauge()

	activationTerminated := &clustering.ActivationTerminated{
		Pid:             msg.Who,
		ClusterIdentity: meta.ID,
	}
	p.partitionManager.cluster.MemberList.BroadcastEvent(activationTerminated, true)

	delete(p.actors, key)
	delete(p.pidToKey, msg.Who.Id)
}

func (p *placementActor) onStopping(ctx actor.Context) {
	futures := make(map[activationKey]actor.Future, len(p.actors))

	for key, meta := range p.actors {
		futures[key] = ctx.PoisonFuture(meta.PID)
	}

	for key, future := range futures {
		err := future.Wait()
		if err != nil {
			ctx.Logger().Error("Failed to poison actor", slog.String("identity", key.identity), slog.String("kind", key.kind), slog.Any("error", err))
		}
	}
}

func (p *placementActor) onActivationRequest(msg *clustering.ActivationRequest, ctx actor.Context) {
	if msg == nil || msg.ClusterIdentity == nil || msg.ClusterIdentity.Identity == "" || msg.ClusterIdentity.Kind == "" {
		ctx.Logger().Error("Invalid activation request with missing ClusterIdentity")
		ctx.Respond(&clustering.ActivationResponse{Failed: true})
		return
	}

	if owner := p.partitionManager.getOwner(msg.ClusterIdentity); !p.isLocalOwner(owner) {
		ctx.Logger().Warn("Rejected activation request for identity owned by another member",
			slog.String("identity", msg.ClusterIdentity.Identity),
			slog.String("kind", msg.ClusterIdentity.Kind),
			slog.String("ownerID", owner.GetId()),
			slog.String("me", p.cluster.ActorSystem.Address()))
		ctx.Respond(&clustering.ActivationResponse{Failed: true})
		return
	}

	key := activationKey{kind: msg.ClusterIdentity.Kind, identity: msg.ClusterIdentity.Identity}
	meta, found := p.actors[key]
	if found {
		response := &clustering.ActivationResponse{
			Pid: meta.PID,
		}
		ctx.Respond(response)
		return
	}

	clusterKind := p.cluster.GetClusterKind(msg.ClusterIdentity.Kind)
	if clusterKind == nil {
		ctx.Logger().Error("Unknown cluster kind", slog.String("kind", msg.ClusterIdentity.Kind))

		// Reply with a failed activation so callers can handle the error.
		ctx.Respond(&clustering.ActivationResponse{Failed: true})
		return
	}

	props := clustering.WithClusterIdentity(clusterKind.Props, msg.ClusterIdentity)

	start := time.Now()
	pid := ctx.SpawnPrefix(props, msg.ClusterIdentity.Identity)
	clusterKind.Inc()
	if p.cluster.MetricsEnabled() {
		attrs := append(
			actor.SystemLabels(p.cluster.ActorSystem),
			attribute.String("clusterkind", msg.ClusterIdentity.Kind),
		)
		p.cluster.Metrics().ClusterActorSpawnDuration.Record(context.Background(), time.Since(start).Seconds(), metric.WithAttributes(attrs...))
		p.updateVirtualActorsGauge()
	}

	p.track(msg.ClusterIdentity, pid)

	response := &clustering.ActivationResponse{
		Pid: pid,
	}

	ctx.Respond(response)
}

func (p *placementActor) updateVirtualActorsGauge() {
	if !p.cluster.MetricsEnabled() {
		return
	}
	p.cluster.Metrics().VirtualActorsCount.Set(p.cluster.VirtualActorCount())
}

func (p *placementActor) track(identity *clustering.ClusterIdentity, pid *actor.PID) {
	key := activationKey{kind: identity.Kind, identity: identity.Identity}
	p.actors[key] = GrainMeta{ID: identity, PID: pid}
	p.pidToKey[pid.Id] = key
}

// A provider may advertise a pod IP for a system reached by DNS, or
// supply its own member ID for the system's advertised address.
func (p *placementActor) isLocalOwner(owner *clustering.Member) bool {
	system := p.cluster.ActorSystem
	return owner != nil && (owner.Id == system.ID || owner.Address() == system.Address())
}

func (p *placementActor) onClusterTopology(routing *clustering.Rendezvous, ctx actor.Context) {
	for _, meta := range p.actors {
		if !p.isLocalOwner(routing.GetMemberByClusterIdentity(meta.ID)) {
			ctx.Poison(meta.PID)
		}
	}
}
