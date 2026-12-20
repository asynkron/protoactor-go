package cluster

import (
	"context"
	"log/slog"
	"sync"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/asynkron/protoactor-go/remote"
	"google.golang.org/protobuf/types/known/anypb"
)

// MemberList is responsible to keep track of the current cluster topology
// it does so by listening to changes from the ClusterProvider.
// the default ClusterProvider is consul.ConsulProvider which uses the Consul HTTP API to scan for changes
type MemberList struct {
	cluster              *Cluster
	mutex                sync.RWMutex
	members              *MemberSet
	memberStrategyByKind map[string]MemberStrategy

	eventSteam        *eventstream.EventStream
	membershipSub     *eventstream.Subscription
	topologyConsensus ConsensusHandler
}

func NewMemberList(cluster *Cluster) *MemberList {
	memberList := &MemberList{
		cluster:              cluster,
		members:              emptyMemberSet,
		memberStrategyByKind: make(map[string]MemberStrategy),
		eventSteam:           cluster.ActorSystem.EventStream,
	}
	memberList.membershipSub = memberList.eventSteam.Subscribe(func(evt interface{}) {
		switch t := evt.(type) {
		case *GossipUpdate:
			if t == nil || t.Key != TopologyKey || t.Value == nil {
				break
			}

			// get blocked members from all other member states
			// and merge that with our own blocked set, never blocking ourselves
			var topology ClusterTopology
			if err := t.Value.UnmarshalTo(&topology); err != nil {
				cluster.Logger().Warn("could not unpack into ClusterTopology proto.Message form Any", slog.Any("error", err))

				break
			}
			if len(topology.Blocked) > 0 && memberList.cluster.Remote != nil {
				selfID := memberList.cluster.ActorSystem.ID
				toBlock := make([]string, 0, len(topology.Blocked))
				for _, id := range topology.Blocked {
					if id != "" && id != selfID {
						toBlock = append(toBlock, id)
					}
				}
				if len(toBlock) > 0 {
					memberList.cluster.Remote.BlockList().Block(toBlock...)
				}
			}
		}
	})

	return memberList
}

func (ml *MemberList) stopMemberList() {
	if ml.membershipSub != nil {
		ml.eventSteam.Unsubscribe(ml.membershipSub)
		ml.membershipSub = nil
	}
}

// InitializeTopologyConsensus registers a consensus check for the cluster topology hash.
func (ml *MemberList) InitializeTopologyConsensus() {
	ml.topologyConsensus = ml.cluster.Gossip.RegisterConsensusCheck("topology", func(any *anypb.Any) (uint64, error) {
		var topology ClusterTopology
		if err := any.UnmarshalTo(&topology); err != nil {
			ml.cluster.Logger().Error("could not unpack topology message", slog.Any("error", err))
			return 0, err
		}
		return topology.TopologyHash, nil
	})
}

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

func (ml *MemberList) GetActivatorMember(kind string, requestSourceAddress string) string {
	ml.mutex.RLock()
	defer ml.mutex.RUnlock()

	var res string
	if memberStrategy, ok := ml.memberStrategyByKind[kind]; ok {
		res = memberStrategy.GetActivator(requestSourceAddress)
	}

	return res
}

func (ml *MemberList) Length() int {
	ml.mutex.RLock()
	defer ml.mutex.RUnlock()
	return ml.members.Len()
}

func (ml *MemberList) Members() *MemberSet {
	ml.mutex.RLock()
	defer ml.mutex.RUnlock()
	return ml.members
}

func (ml *MemberList) UpdateClusterTopology(members Members) {
	ml.mutex.Lock()

	// TLDR:
	// this method basically filters out any member status in the blocked list
	// then makes a delta between new and old members
	// notifying the cluster accordingly which members left or joined

	topology, done, active, joined, left := ml.getTopologyChanges(members)
	if done {
		ml.mutex.Unlock()
		return
	}

	// include any new blocked members into the known set of blocked members, never blocking ourselves
	if ml.cluster.Remote != nil {
		selfID := ml.cluster.ActorSystem.ID
		for _, m := range left.Members() {
			if m.Id != selfID {
				ml.cluster.Remote.BlockList().Block(m.Id)
			}
		}
	}

	ml.members = active

	// update member strategies for left/joined members while holding ml.mutex
	leftMembers := left.Members()
	for _, m := range leftMembers {
		ml.memberLeave(m)
	}
	for _, m := range joined.Members() {
		ml.memberJoin(m)
	}

	// Release ml.mutex before publishing synchronous EventStream notifications so
	// listeners querying MemberList (Length/Members/ContainsMemberID) cannot self-deadlock.
	ml.mutex.Unlock()

	for _, m := range leftMembers {
		ml.TerminateMember(m)
	}

	ml.cluster.ActorSystem.EventStream.Publish(topology)

	ml.cluster.Logger().Info("Updated ClusterTopology",
		slog.Uint64("topology-hash", topology.TopologyHash),
		slog.Int("members", len(topology.Members)),
		slog.Int("joined", len(topology.Joined)),
		slog.Int("left", len(topology.Left)),
		slog.Int("blocked", len(topology.Blocked)),
		slog.Int("membersFromProvider", len(members)))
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
	memberSet := NewMemberSet(members)

	// get active members
	// (this bit means that we will never allow a member that failed a health check to join back in)
	blocked := ml.cluster.GetBlockedMembers().ToSlice()

	active = memberSet.ExceptIds(blocked)

	// nothing changed? exit
	if active.Equals(ml.members) {
		return nil, true, nil, nil, nil
	}

	left = ml.members.Except(active)
	joined = active.Except(ml.members)

	topology = &ClusterTopology{
		TopologyHash: active.TopologyHash(),
		Members:      active.Members(),
		Left:         left.Members(),
		Joined:       joined.Members(),
	}

	return topology, false, active, joined, left
}

func (ml *MemberList) TerminateMember(m *Member) {
	// tell the world that this endpoint should is no longer relevant
	ml.cluster.ActorSystem.EventStream.Publish(&remote.EndpointTerminatedEvent{
		Address: m.Address(),
	})
}

func (ml *MemberList) BroadcastEvent(message interface{}, includeSelf bool) {
	ml.mutex.RLock()
	members := ml.members
	ml.mutex.RUnlock()

	for _, m := range members.members {
		if !includeSelf && m.Id == ml.cluster.ActorSystem.ID {
			continue
		}

		pid := actor.NewPID(m.Address(), "eventstream")
		ml.cluster.ActorSystem.Root.Send(pid, message)
	}
}

func (ml *MemberList) ContainsMemberID(memberID string) bool {
	ml.mutex.RLock()
	defer ml.mutex.RUnlock()
	return ml.members.ContainsID(memberID)
}

func (ml *MemberList) containsAddress(address string) bool {
	ml.mutex.RLock()
	members := ml.members
	ml.mutex.RUnlock()
	for _, m := range members.members {
		if m.Address() == address {
			return true
		}
	}
	return false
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
