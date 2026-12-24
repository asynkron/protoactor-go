// Copyright (C) 2017 - 2024 Asynkron AB All rights reserved

package cluster

import (
	"log/slog"
	"sync"
	"time"

	"github.com/asynkron/gofun/set"
	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster/gossip"
	"google.golang.org/protobuf/proto"
)

// convenience customary type to represent an empty value
// that takes no space in memory.
type empty struct{}

// localClusterTopology marks a snapshot delivered by the local event stream.
// A protobuf sent directly by a remote actor must not change local routing.
type localClusterTopology struct{ *ClusterTopology }

// GossipActor exchanges state with active cluster members.
type GossipActor struct {
	gossipRequestTimeout time.Duration
	gossip               *Informer

	// Cache each active member's gossip actor name after discovery.
	peerActors *sync.Map

	throttler actor.ShouldThrottle
}

// NewGossipActor creates the gossip actor for one cluster member.
func NewGossipActor(requestTimeout time.Duration, myID string, getBlockedMembers func() set.Set[string], fanOut int, maxSend int, system *actor.ActorSystem) *GossipActor {

	logger := system.Logger()
	informer := newInformer(myID, getBlockedMembers, fanOut, maxSend, logger)
	gossipActor := GossipActor{
		gossipRequestTimeout: requestTimeout,
		gossip:               informer,
		peerActors:           new(sync.Map),
	}

	gossipActor.throttler = actor.NewThrottleWithLogger(logger, 3, 60*time.Second, func(logger *slog.Logger, counter int32) {
		logger.Debug("[Gossip] Sending GossipRequest", slog.Int("throttled", int(counter)))
	})

	return &gossipActor
}

// Receive handles local state changes and gossip exchanges.
func (ga *GossipActor) Receive(ctx actor.Context) {
	switch r := ctx.Message().(type) {
	case *actor.Started, *actor.Stopping, *actor.Stopped, *actor.Touch:
		// pass
	case *SetGossipState:
		ga.onSetGossipState(r, ctx)
	case *SetGossipMapState:
		ga.onSetGossipMapState(r, ctx)
	case *GetGossipMapStateRequest:
		ga.onGetGossipMapStateRequest(r, ctx)
	case *RemoveGossipMapState:
		ga.onRemoveGossipMapState(r, ctx)
	case *GetGossipMapKeysRequest:
		ga.onGetGossipMapKeys(r, ctx)
	case *GetGossipStateRequest:
		ga.onGetGossipStateKey(r, ctx)
	case *gossip.GossipRequest:
		ga.onGossipRequest(r.GetMemberId(), r.GetState(), false, ctx)
	case *GossipRequest:
		ga.onGossipRequest(r.GetFromMemberId(), r.GetState(), true, ctx)
	case *SendGossipStateRequest:
		ga.onSendGossipState(ctx)
	case *AddConsensusCheck:
		ga.onAddConsensusCheck(r)
	case *RemoveConsensusCheck:
		ga.onRemoveConsensusCheck(r)
	case localClusterTopology:
		if r.ClusterTopology != nil {
			ga.gossip.setLocalMemberID(localMemberID(r.Members, ctx.ActorSystem()))
			ga.gossip.UpdateClusterTopology(r.ClusterTopology)
			ga.peerActors.Range(func(id, _ any) bool {
				if _, active := ga.gossip.activeMemberIDs[id.(string)]; !active {
					ga.peerActors.Delete(id)
				}
				return true
			})
		}
	case *ClusterTopology:
		// Only the local provider may change membership.
	case *gossip.GossipResponse, *GossipResponse:
		ctx.Logger().Error("GossipResponse should not be received by GossipActor") // it should be a response to a request
	default:
		ctx.Logger().Warn("Gossip received unknown message request", slog.Any("message", r))
	}
}

func (ga *GossipActor) onAddConsensusCheck(r *AddConsensusCheck) {
	ga.gossip.AddConsensusCheck(r.ID, r.Check)
}

func (ga *GossipActor) onRemoveConsensusCheck(r *RemoveConsensusCheck) {
	ga.gossip.RemoveConsensusCheck(r.ID)
}

func (ga *GossipActor) onGetGossipStateKey(r *GetGossipStateRequest, ctx actor.Context) {
	state := ga.gossip.GetState(r.GossipStateKey)
	// Callers own their responses and may modify them while a send is in flight.
	for id, value := range state {
		state[id] = proto.CloneOf(value)
	}
	res := NewGetGossipStateResponse(state)
	ctx.Respond(&res)
}

func (ga *GossipActor) onGossipRequest(memberID string, state *GossipState, legacy bool, ctx actor.Context) {
	cluster := GetCluster(ctx.ActorSystem())
	if legacy && cluster != nil && memberID == ga.gossip.myID {
		// Old Go senders populated field 2 with the destination ID. Resolve
		// their actual ID from the provider, never from the payload's keys.
		if sender := ctx.Sender(); sender != nil && sender.Address != ctx.ActorSystem().Address() {
			memberID = cluster.memberIDAt(sender.Address)
		}
	}
	rejected := state == nil || cluster == nil || !cluster.acceptsGossip(memberID, ctx.Sender())
	if !rejected {
		if legacy {
			ga.rememberPeer(memberID, legacyGossipActorName)
			state = translateGossipKeys(state, currentGossipKeys)
		} else {
			ga.rememberPeer(memberID, DefaultGossipActorName)
		}
		ga.ReceiveState(state, ctx)
	}
	if ctx.Sender() == nil {
		return
	}
	if legacy && rejected && ctx.Sender().Address != ctx.ActorSystem().Address() {
		// Old binaries interpret any GossipResponse as success. A dead
		// letter leaves their offsets pending until discovery catches up.
		ctx.Respond(&actor.DeadLetterResponse{Target: ctx.Self()})
	} else if legacy {
		ctx.Respond(&GossipResponse{Rejected: rejected})
	} else {
		ctx.Respond(&gossip.GossipResponse{Rejected: rejected})
	}
}

func (c *Cluster) memberIDAt(address string) string {
	for _, peer := range c.MemberList.Members().Members() {
		if peer.Address() == address {
			return peer.Id
		}
	}
	return ""
}

func (c *Cluster) acceptsGossip(memberID string, sender *actor.PID) bool {
	if memberID == "" || c.MemberList == nil || c.Remote == nil || c.Remote.BlockList().IsBlocked(memberID) {
		return false
	}
	member := c.MemberList.Members().GetMemberById(memberID)
	return member != nil && (sender == nil || sender.Address == c.ActorSystem.Address() || member.Address() == sender.Address)
}

func (ga *GossipActor) onSetGossipState(r *SetGossipState, ctx actor.Context) {
	key, message := r.GossipStateKey, r.Value
	ctx.Logger().Debug("Setting GossipState", slog.String("key", key), slog.Any("message", message))
	ga.gossip.SetState(key, message)

	if ctx.Sender() != nil {
		ctx.Respond(&SetGossipStateResponse{})
	}
}

func (ga *GossipActor) onSendGossipState(ctx actor.Context) {
	ga.gossip.SendState(func(memberState *MemberStateDelta, member *Member) {
		ga.sendGossipForMember(member, memberState, ctx)
	})
	ctx.Respond(&SendGossipStateResponse{})
}

// ReceiveState merges newer values and publishes their change notifications.
func (ga *GossipActor) ReceiveState(remoteState *GossipState, ctx actor.Context) {
	// stream our updates
	updates := ga.gossip.ReceiveState(remoteState)
	for _, update := range updates {
		ctx.ActorSystem().EventStream.Publish(update)
	}
}

// Older Go versions close a remoting stream on an unrecognized protobuf
// name. Touch is supported by both runtimes and avoids losing other traffic
// in the same batch during a rolling upgrade.
func (ga *GossipActor) discoverGossipActor(member *Member, delta *MemberStateDelta, name string, ctx actor.Context) {
	pid := actor.NewPID(member.Address(), name)
	future := ctx.RequestFuture(pid, &actor.Touch{}, ga.gossipRequestTimeout)
	ctx.ReenterAfter(future, func(res any, err error) {
		cluster := GetCluster(ctx.ActorSystem())
		if cluster == nil || !cluster.acceptsGossip(member.Id, nil) {
			return
		}
		if err == actor.ErrDeadLetter && name == DefaultGossipActorName {
			ga.discoverGossipActor(member, delta, legacyGossipActorName, ctx)
			return
		}
		if _, ok := res.(*actor.Touched); err == nil && ok {
			ga.rememberPeer(member.Id, name)
			ga.sendGossipForMember(member, delta, ctx)
		}
	})
}

func (ga *GossipActor) rememberPeer(id, name string) {
	if current, _ := ga.peerActors.Load(id); current != name {
		ga.peerActors.Store(id, name)
	}
}

func (ga *GossipActor) sendGossipForMember(member *Member, delta *MemberStateDelta, ctx actor.Context) {
	value, ok := ga.peerActors.Load(member.Id)
	if !ok {
		ga.discoverGossipActor(member, delta, DefaultGossipActorName, ctx)
		return
	}
	name := value.(string)
	if ga.throttler() == actor.Open {
		ctx.Logger().Debug("Sending GossipRequest", slog.String("MemberId", member.Id))
	}

	var request any
	legacy := name == legacyGossipActorName
	if legacy {
		request = &GossipRequest{FromMemberId: ga.gossip.myID, State: translateGossipKeys(delta.State, legacyGossipKeys)}
	} else {
		request = &gossip.GossipRequest{MemberId: ga.gossip.myID, State: delta.State}
	}
	future := ctx.RequestFuture(actor.NewPID(member.Address(), name), request, ga.gossipRequestTimeout)
	ctx.ReenterAfter(future, func(res any, err error) {
		if err != nil {
			if err == actor.ErrDeadLetter {
				ga.peerActors.CompareAndDelete(member.Id, name)
			}
			ctx.Logger().Debug("Gossip request failed", slog.String("memberID", member.Id), slog.Any("error", err))
			return
		}
		acknowledgeGossip(GetCluster(ctx.ActorSystem()), delta, legacy, res)
	})
}

// A response is only an acknowledgement. Never merge its payload or
// advance offsets for a departed peer, a rejection or an unexpected type.
func acknowledgeGossip(cluster *Cluster, delta *MemberStateDelta, legacy bool, response any) {
	if cluster == nil || !cluster.acceptsGossip(delta.TargetMemberID, nil) {
		return
	}
	switch reply := response.(type) {
	case *gossip.GossipResponse:
		if !legacy && reply != nil && !reply.Rejected {
			delta.CommitOffsets()
		}
	case *GossipResponse:
		if legacy && reply != nil && !reply.Rejected {
			delta.CommitOffsets()
		}
	}
}

func (ga *GossipActor) onSetGossipMapState(r *SetGossipMapState, ctx actor.Context) {
	if ga.throttler() == actor.Open {
		ctx.Logger().Debug("Setting GossipMapState", slog.String("key", r.MapKey), slog.Any("message", r.Value))
	}
	ga.gossip.SetMapState(r.GossipStateKey, r.MapKey, r.Value)
}

func (ga *GossipActor) onRemoveGossipMapState(r *RemoveGossipMapState, ctx actor.Context) {
	if ga.throttler() == actor.Open {
		ctx.Logger().Debug("Removing GossipMapState", slog.String("key", r.MapKey))
	}
	ga.gossip.RemoveMapState(r.GossipStateKey, r.MapKey)
}

func (ga *GossipActor) onGetGossipMapKeys(r *GetGossipMapKeysRequest, ctx actor.Context) {
	if ga.throttler() == actor.Open {
		ctx.Logger().Debug("Getting GossipMapKeys", slog.String("key", r.GossipStateKey))
	}
	keys := ga.gossip.GetMapKeys(r.GossipStateKey)
	res := &GetGossipMapKeysResponse{
		MapKeys: keys,
	}
	ctx.Respond(res)
}

func (ga *GossipActor) onGetGossipMapStateRequest(r *GetGossipMapStateRequest, ctx actor.Context) {
	if ga.throttler() == actor.Open {
		ctx.Logger().Debug("Setting GossipMapState", slog.String("key", r.MapKey))
	}
	a := ga.gossip.GetMapState(r.GossipStateKey, r.MapKey)
	res := &GetGossipMapStateResponse{
		Value: a,
	}
	ctx.Respond(res)
}
