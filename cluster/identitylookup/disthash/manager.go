package disthash

import (
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	clustering "github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/eventstream"
)

const (
	// PartitionActivatorActorName is the name used for the partition activator actor.
	PartitionActivatorActorName = "partition-activator"
)

// Manager coordinates partition ownership and routing for virtual actors.
type Manager struct {
	cluster        *clustering.Cluster
	topologySub    *eventstream.Subscription
	placementActor *actor.PID
	rdvMutex       sync.RWMutex
	rdv            *clustering.Rendezvous
}

func newPartitionManager(c *clustering.Cluster) *Manager {
	return &Manager{
		cluster: c,
		rdv:     clustering.NewRendezvous(),
	}
}

// Start initializes the manager and begins listening for topology changes.
func (pm *Manager) Start() {
	pm.cluster.Logger().Info("Started partition manager")
	system := pm.cluster.ActorSystem

	activatorProps := actor.PropsFromProducer(func() actor.Actor { return newPlacementActor(pm.cluster, pm) })
	pm.placementActor, _ = system.Root.SpawnNamed(activatorProps, PartitionActivatorActorName)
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
	system := pm.cluster.ActorSystem
	system.EventStream.Unsubscribe(pm.topologySub)

	err := system.Root.PoisonFuture(pm.placementActor).Wait()
	if err != nil {
		pm.cluster.Logger().Error("Failed to shutdown partition placement actor", slog.Any("error", err))
	}

	pm.cluster.Logger().Info("Stopped PartitionManager")
}

// PidOfActivatorActor returns the PID of the partition activator on the given node.
func (pm *Manager) PidOfActivatorActor(addr string) *actor.PID {
	return actor.NewPID(addr, PartitionActivatorActorName)
}

func (pm *Manager) onClusterTopology(topology *clustering.ClusterTopology) {
	pm.rdvMutex.Lock()
	defer pm.rdvMutex.Unlock()

	// gather member addresses to provide a concise summary log while
	// keeping detailed member data available at debug level
	memberAddrs := make([]string, len(topology.Members))
	for i, member := range topology.Members {
		addr := member.Host + ":" + strconv.Itoa(int(member.Port))
		pm.cluster.Logger().Debug("Topology member", slog.String("id", member.Id), slog.String("address", addr), slog.String("kinds", strings.Join(member.Kinds, ",")))
		memberAddrs[i] = addr
	}
	// log the overall topology change in a single info log
	pm.cluster.Logger().Info("onClusterTopology", slog.Uint64("topology-hash", topology.TopologyHash), slog.Int("member-count", len(memberAddrs)), slog.String("members", strings.Join(memberAddrs, ",")))

	pm.rdv = clustering.NewRendezvous()
	pm.rdv.UpdateMembers(topology.Members)
	pm.cluster.ActorSystem.Root.Send(pm.placementActor, topology)
}

// Get resolves the PID responsible for the given cluster identity.
// Returns nil if the cluster kind is unknown or activation failed.
func (pm *Manager) Get(identity *clustering.ClusterIdentity) *actor.PID {
	pm.rdvMutex.RLock()
	ownerAddress := pm.rdv.GetByClusterIdentity(identity)
	pm.rdvMutex.RUnlock()
	// The owner is a routing snapshot, not an activation lease. Topology changes
	// must progress while the request waits; existing failure/retry handling
	// and placement topology messages handle an owner that moves or leaves.

	if ownerAddress == "" {
		return nil
	}

	ownerPID := pm.PidOfActivatorActor(ownerAddress)
	request := &clustering.ActivationRequest{
		ClusterIdentity: identity,
		RequestId:       "",
	}
	future := pm.cluster.ActorSystem.Root.RequestFuture(ownerPID, request, 5*time.Second)
	result, err := future.Result()
	if err != nil {
		return nil
	}
	response, ok := result.(*clustering.ActivationResponse)
	if !ok || response.Failed {
		return nil
	}
	return response.Pid
}
