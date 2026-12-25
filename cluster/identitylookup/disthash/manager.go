package disthash

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	clustering "github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/eventstream"
)

const (
	// PartitionActivatorActorName is the name used for the partition activator actor.
	PartitionActivatorActorName = "partition-activator"
)

// localClusterTopology carries the exact routing snapshot installed by the manager.
// It cannot arrive as a protobuf on a remote stream.
type localClusterTopology struct {
	routing *clustering.Rendezvous
}

// Manager coordinates partition ownership and routing for virtual actors.
type Manager struct {
	cluster        *clustering.Cluster
	topologySub    *eventstream.Subscription
	placementActor *actor.PID
	activatorName  string
	newRouting     func() *clustering.Rendezvous
	stopOnce       sync.Once
	rdv            atomic.Pointer[clustering.Rendezvous]
}

func newPartitionManager(c *clustering.Cluster) *Manager {
	return &Manager{cluster: c, activatorName: PartitionActivatorActorName, newRouting: clustering.NewRendezvous}
}

// Start initializes the manager and begins listening for topology changes.
func (pm *Manager) Start() {
	pm.cluster.Logger().Info("Started partition manager")
	system := pm.cluster.ActorSystem

	activatorProps := actor.PropsFromProducer(func() actor.Actor { return newPlacementActor(pm.cluster, pm) })
	pm.placementActor, _ = system.Root.SpawnNamed(activatorProps, pm.activatorName)
	pm.cluster.Logger().Info("Started partition placement actor")

	pm.topologySub = system.EventStream.
		Subscribe(func(ev interface{}) {
			if topology, ok := ev.(*clustering.ClusterTopology); ok {
				pm.onClusterTopology(topology)
			}
		})
}

// Stop terminates the placement actor and unsubscribes from topology events.
func (pm *Manager) Stop() {
	pm.stopOnce.Do(func() {
		system := pm.cluster.ActorSystem
		system.EventStream.Unsubscribe(pm.topologySub)
		if pm.placementActor != nil {
			if err := system.Root.PoisonFuture(pm.placementActor).Wait(); err != nil {
				pm.cluster.Logger().Error("Failed to shut down placement actor", slog.Any("error", err))
			}
		}
	})
}

// PidOfActivatorActor returns the PID of the partition activator on the given node.
func (pm *Manager) PidOfActivatorActor(addr string) *actor.PID {
	return actor.NewPID(addr, pm.activatorName)
}

func (pm *Manager) onClusterTopology(topology *clustering.ClusterTopology) {
	if topology == nil {
		return
	}
	members := make(clustering.Members, 0, len(topology.Members))
	for _, member := range topology.Members {
		if member != nil {
			members = append(members, member)
		}
	}

	routing := pm.newRouting()
	routing.UpdateMembers(members)
	pm.rdv.Store(routing)
	pm.cluster.Logger().Info("Updated partition routing", slog.Uint64("topology-hash", topology.TopologyHash), slog.Int("members", len(members)))
	if pm.placementActor != nil {
		pm.cluster.ActorSystem.Root.Send(pm.placementActor, localClusterTopology{routing})
	}
}

func (pm *Manager) getOwner(identity *clustering.ClusterIdentity) *clustering.Member {
	routing := pm.rdv.Load()
	if routing == nil || identity == nil || identity.Kind == "" || identity.Identity == "" {
		return nil
	}
	return routing.GetMemberByClusterIdentity(identity)
}

// Get resolves the PID responsible for the given cluster identity.
// Returns nil if the cluster kind is unknown or activation failed.
func (pm *Manager) Get(identity *clustering.ClusterIdentity) *actor.PID {
	return pm.getWithContext(context.Background(), identity)
}

func (pm *Manager) getWithContext(ctx context.Context, identity *clustering.ClusterIdentity) *actor.PID {
	if ctx.Err() != nil {
		return nil
	}
	owner := pm.getOwner(identity)
	// The owner is a routing snapshot, not an activation lease. Topology changes
	// must progress while the request waits; existing failure/retry handling
	// and placement topology messages handle an owner that moves or leaves.

	if owner == nil {
		return nil
	}

	ownerPID := pm.PidOfActivatorActor(owner.Address())
	request := &clustering.ActivationRequest{
		ClusterIdentity: identity,
		RequestId:       "",
	}
	future := pm.cluster.ActorSystem.Root.RequestFuture(ownerPID, request, 5*time.Second)
	result, err := actor.ResultWithContext(ctx, future)
	if err != nil {
		return nil
	}
	response, ok := result.(*clustering.ActivationResponse)
	if !ok || response == nil || response.Failed {
		return nil
	}
	return response.Pid
}
