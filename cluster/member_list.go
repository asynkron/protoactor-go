package cluster

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/asynkron/protoactor-go/remote"
	"google.golang.org/protobuf/types/known/anypb"
)

// MemberList tracks the current provider snapshot and publishes ordered changes.
type MemberList struct {
	cluster              *Cluster
	mutex                sync.RWMutex
	members              atomic.Pointer[MemberSet]
	publishing           bool
	pending              []*ClusterTopology
	memberStrategyByKind map[string]MemberStrategy

	eventStream       *eventstream.EventStream
	topologyConsensus ConsensusHandler
	membershipSub     *eventstream.Subscription
}

// NewMemberList creates an empty topology and subscribes to membership gossip.
func NewMemberList(cluster *Cluster) *MemberList {
	memberList := &MemberList{
		cluster:              cluster,
		memberStrategyByKind: make(map[string]MemberStrategy),
		eventStream:          cluster.ActorSystem.EventStream,
	}
	memberList.members.Store(emptyMemberSet)
	memberList.membershipSub = memberList.eventStream.Subscribe(func(evt interface{}) {
		switch t := evt.(type) {
		case *GossipUpdate:
			if t == nil || t.Key != TopologyKey || t.Value == nil || cluster.Remote == nil {
				break
			}

			var topology ClusterTopology
			if err := t.Value.UnmarshalTo(&topology); err != nil {
				cluster.Logger().Warn("could not unpack into ClusterTopology proto.Message form Any", slog.Any("error", err))

				break
			}
			self := localMemberID(memberList.Members().Members(), cluster.ActorSystem)
			blocked := topology.Blocked[:0]
			for _, id := range topology.Blocked {
				if id != "" && id != self && id != cluster.ActorSystem.ID {
					blocked = append(blocked, id)
				}
			}
			memberList.blockMembers(blocked...)
		}
	})

	return memberList
}

func (ml *MemberList) stopMemberList() {
	ml.eventStream.Unsubscribe(ml.membershipSub)
}

// InitializeTopologyConsensus registers a consensus check for the cluster topology hash.
func (ml *MemberList) InitializeTopologyConsensus() {
	ml.topologyConsensus = ml.cluster.Gossip.RegisterConsensusCheck(TopologyKey, func(value *anypb.Any) (uint64, error) {
		var topology ClusterTopology
		if err := value.UnmarshalTo(&topology); err != nil {
			ml.cluster.Logger().Error("could not unpack topology message", slog.Any("error", err))
			return 0, err
		}
		return topology.TopologyHash, nil
	})
}

// TopologyConsensus returns the current consensus topology hash, if established.
func (ml *MemberList) TopologyConsensus(ctx context.Context) (uint64, bool) {
	if ml.topologyConsensus == nil {
		return 0, false
	}
	result, ok := ml.topologyConsensus.TryGetConsensus(ctx)
	if ok {
		res, _ := result.(uint64)

		return res, true
	}

	return 0, false
}

// GetActivatorMember selects an activator address for a cluster kind.
func (ml *MemberList) GetActivatorMember(kind string, requestSourceAddress string) string {
	ml.mutex.RLock()
	defer ml.mutex.RUnlock()

	var res string
	if memberStrategy, ok := ml.memberStrategyByKind[kind]; ok {
		res = memberStrategy.GetActivator(requestSourceAddress)
	}

	return res
}

// Length returns the number of active members.
func (ml *MemberList) Length() int {
	return ml.Members().Len()
}

// Members returns the current read-only member snapshot.
func (ml *MemberList) Members() *MemberSet {
	return ml.members.Load()
}

// UpdateClusterTopology applies a complete provider snapshot and publishes changes.
func (ml *MemberList) UpdateClusterTopology(members Members) {
	ml.mutex.Lock()
	defer ml.mutex.Unlock()
	ml.updateClusterTopology(members)
}

// Refresh routing immediately when gossip expires or excludes a member.
// Read the snapshot under the same lock as provider updates so a delayed
// gossip event cannot revert a newer topology.
func (ml *MemberList) blockMembers(ids ...string) {
	if len(ids) == 0 || ml.cluster.Remote == nil {
		return
	}
	ml.mutex.Lock()
	defer ml.mutex.Unlock()
	ml.cluster.Remote.BlockList().Block(ids...)
	current := ml.Members()
	for _, id := range ids {
		if current.ContainsID(id) {
			ml.updateClusterTopology(current.Members())
			return
		}
	}
}

// The caller holds mutex.
func (ml *MemberList) updateClusterTopology(members Members) {
	topology, unchanged, active, joined, left := ml.getTopologyChanges(members)
	if unchanged {
		return
	}

	system := ml.cluster.ActorSystem
	var departed []string
	for _, member := range left.Members() {
		if member.Id != system.ID && member.Address() != system.Address() {
			departed = append(departed, member.Id)
		}
		ml.memberLeave(member)
	}
	if ml.cluster.Remote != nil {
		ml.cluster.Remote.BlockList().Block(departed...)
		if blocked := ml.cluster.GetBlockedMembers(); blocked.Size() > 0 {
			topology.Blocked = blocked.ToSlice()
		}
	}
	for _, member := range joined.Members() {
		ml.memberJoin(member)
	}
	ml.members.Store(active)

	// EventStream invokes subscribers synchronously. A concurrent or reentrant
	// update can finish its state change, but must queue behind the publisher
	// that is already delivering the previous snapshot.
	ml.pending = append(ml.pending, topology)
	if ml.publishing {
		return
	}
	ml.publishing = true
	defer func() { ml.publishing = false }()
	for len(ml.pending) != 0 {
		change := ml.pending[0]
		ml.pending[0] = nil
		if len(ml.pending) == 1 {
			ml.pending = ml.pending[:0]
		} else {
			ml.pending = ml.pending[1:]
		}
		ml.publishChanges(change)
	}
}

// The caller owns mutex on entry and exit, even if a subscriber panics.
func (ml *MemberList) publishChanges(topology *ClusterTopology) {
	ml.mutex.Unlock()
	defer ml.mutex.Lock()
	for _, member := range topology.Left {
		ml.TerminateMember(member)
	}
	ml.eventStream.Publish(topology)
	ml.cluster.Logger().Info("Updated ClusterTopology",
		slog.Uint64("topology-hash", topology.TopologyHash),
		slog.Int("members", len(topology.Members)),
		slog.Int("joined", len(topology.Joined)),
		slog.Int("left", len(topology.Left)))
}

// Providers may assign a member ID that differs from the actor system ID.
// The advertised address identifies the local entry without parsing provider IDs.
func localMemberID(members Members, system *actor.ActorSystem) string {
	for _, member := range members {
		if member != nil && member.Id != "" && member.Address() == system.Address() {
			return member.Id
		}
	}
	return system.ID
}

func (ml *MemberList) memberJoin(joiningMember *Member) {
	ml.cluster.Logger().Info("member joined", slog.String("member", joiningMember.Id))

	for _, kind := range joiningMember.Kinds {
		if ml.memberStrategyByKind[kind] == nil {
			ml.memberStrategyByKind[kind] = ml.getMemberStrategyByKind(kind)
		}

		ml.memberStrategyByKind[kind].AddMember(joiningMember)
	}
}

func (ml *MemberList) memberLeave(leavingMember *Member) {
	for _, kind := range leavingMember.Kinds {
		if ml.memberStrategyByKind[kind] == nil {
			continue
		}

		ml.memberStrategyByKind[kind].RemoveMember(leavingMember)
	}
}

func (ml *MemberList) getTopologyChanges(members Members) (topology *ClusterTopology, unchanged bool, active *MemberSet, joined *MemberSet, left *MemberSet) {
	blocked := ml.cluster.GetBlockedMembers()
	usable := make(Members, 0, len(members))
	for _, member := range members {
		if member != nil && member.Id != "" && !blocked.Contains(member.Id) {
			usable = append(usable, member)
		}
	}
	active = NewMemberSet(usable)
	current := ml.Members()

	// nothing changed? exit
	if active.Equals(current) {
		return nil, true, nil, nil, nil
	}

	left = current.Except(active)
	joined = active.Except(current)

	topology = &ClusterTopology{
		TopologyHash: active.TopologyHash(),
		Members:      active.Members(),
		Left:         left.Members(),
		Joined:       joined.Members(),
	}

	return topology, false, active, joined, left
}

// TerminateMember publishes endpoint termination for the supplied member.
func (ml *MemberList) TerminateMember(m *Member) {
	ml.cluster.ActorSystem.EventStream.Publish(&remote.EndpointTerminatedEvent{
		Address: m.Address(),
	})
}

// BroadcastEvent sends an event to current members, optionally including this node.
func (ml *MemberList) BroadcastEvent(message interface{}, includeSelf bool) {
	system := ml.cluster.ActorSystem
	for _, m := range ml.Members().Members() {
		if !includeSelf && (m.Id == system.ID || m.Address() == system.Address()) {
			continue
		}

		// New Go peers and Proto.Cluster share the prefixed process name.
		// Before discovery use the name understood by older Go members.
		name := "eventstream"
		if g := ml.cluster.Gossip; g != nil {
			if gossipName, _ := g.peerActors.Load(m.Id); gossipName == DefaultGossipActorName {
				name = "$eventstream"
			}
		}
		pid := actor.NewPID(m.Address(), name)
		ml.cluster.ActorSystem.Root.Send(pid, message)
	}
}

// ContainsMemberID reports whether the member is in the current topology.
func (ml *MemberList) ContainsMemberID(memberID string) bool {
	return ml.Members().ContainsID(memberID)
}

func (ml *MemberList) getMemberStrategyByKind(kind string) MemberStrategy {
	ml.cluster.Logger().Info("creating member strategy", slog.String("kind", kind))

	clusterKind, ok := ml.cluster.TryGetClusterKind(kind)

	if ok {
		if clusterKind.Strategy != nil {
			return clusterKind.Strategy
		}
	}

	strategy := ml.cluster.Config.MemberStrategyBuilder(ml.cluster, kind)
	if strategy != nil {
		return strategy
	}

	return newDefaultMemberStrategy(ml.cluster, kind)
}
