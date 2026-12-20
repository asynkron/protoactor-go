package disthash

import (
	"github.com/asynkron/protoactor-go/actor"
	clustering "github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/eventstream"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// PartitionActivatorActorName is the name used for the partition activator actor.
	PartitionActivatorActorName = "partition-activator"
)

// localClusterTopology wraps a ClusterTopology in an unexported non-protobuf struct
// so placementActor cannot be spoofed with forged remote *ClusterTopology messages.
type localClusterTopology struct {
	topology *clustering.ClusterTopology
}

// Manager coordinates partition ownership and routing for virtual actors.
type Manager struct {
	cluster        *clustering.Cluster
	topologySub    *eventstream.Subscription
	placementActor *actor.PID
	rdvMutex       sync.RWMutex
	rdv            *clustering.Rendezvous
	stopOnce       sync.Once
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
	if pm == nil {
		return
	}
	pm.stopOnce.Do(func() {
		system := pm.cluster.ActorSystem
		if pm.topologySub != nil {
			system.EventStream.Unsubscribe(pm.topologySub)
			pm.topologySub = nil
		}

		if pm.placementActor != nil {
			err := system.Root.PoisonFuture(pm.placementActor).Wait()
			if err != nil {
				pm.cluster.Logger().Error("Failed to shutdown partition placement actor", slog.Any("error", err))
			}
		}

		pm.cluster.Logger().Info("Stopped PartitionManager")
	})
}

// PidOfActivatorActor returns the PID of the partition activator on the given node.
func (pm *Manager) PidOfActivatorActor(addr string) *actor.PID {
	return actor.NewPID(addr, PartitionActivatorActorName)
}

func (pm *Manager) onClusterTopology(tplg *clustering.ClusterTopology) {
	if tplg == nil {
		return
	}
	pm.rdvMutex.Lock()

	// gather non-nil members and addresses to provide a concise summary log while
	// keeping detailed member data available at debug level
	validMembers := make([]*clustering.Member, 0, len(tplg.Members))
	memberAddrs := make([]string, 0, len(tplg.Members))
	for _, m := range tplg.Members {
		if m == nil {
			continue
		}
		validMembers = append(validMembers, m)
		addr := m.Host + ":" + strconv.Itoa(int(m.Port))
		pm.cluster.Logger().Debug("Topology member", slog.String("id", m.Id), slog.String("address", addr), slog.String("kinds", strings.Join(m.Kinds, ",")))
		memberAddrs = append(memberAddrs, addr)
	}
	// log the overall topology change in a single info log
	pm.cluster.Logger().Info("onClusterTopology", slog.Uint64("topology-hash", tplg.TopologyHash), slog.Int("member-count", len(memberAddrs)), slog.String("members", strings.Join(memberAddrs, ",")))

	pm.rdv = clustering.NewRendezvous()
	pm.rdv.UpdateMembers(validMembers)
	placementActor := pm.placementActor
	pm.rdvMutex.Unlock()

	if placementActor != nil {
		pm.cluster.ActorSystem.Root.Send(placementActor, localClusterTopology{topology: tplg})
	}
}

func (pm *Manager) getOwner(identity *clustering.ClusterIdentity) string {
	if pm == nil || identity == nil {
		return ""
	}
	pm.rdvMutex.RLock()
	ownerAddress := pm.rdv.GetByClusterIdentity(identity)
	pm.rdvMutex.RUnlock()
	return ownerAddress
}

// Get resolves the PID responsible for the given cluster identity.
// Returns nil if the cluster kind is unknown or activation failed.
func (pm *Manager) Get(identity *clustering.ClusterIdentity) *actor.PID {
	if pm == nil || identity == nil {
		return nil
	}
	ownerAddress := pm.getOwner(identity)

	if ownerAddress == "" {
		return nil
	}

	identityOwnerPid := pm.PidOfActivatorActor(ownerAddress)
	request := &clustering.ActivationRequest{
		ClusterIdentity: identity,
		RequestId:       "",
	}
	future := pm.cluster.ActorSystem.Root.RequestFuture(identityOwnerPid, request, 5*time.Second)
	res, err := future.Result()
	if err != nil {
		return nil
	}
	typed, ok := res.(*clustering.ActivationResponse)
	if !ok || typed.Failed {
		return nil
	}
	return typed.Pid
}
