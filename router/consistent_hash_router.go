package router

import (
	"log"
	"sync/atomic"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/serialx/hashring"
)

// Hasher provides a routing key for consistent hash routers.
type Hasher interface {
	Hash() string
}

type consistentHashGroupRouter struct {
	GroupRouter
}

type consistentHashPoolRouter struct {
	PoolRouter
}

type hashmapContainer struct {
	hashring  *hashring.HashRing
	routeeMap map[string]*actor.PID
}

type consistentHashRouterState struct {
	hmc    atomic.Pointer[hashmapContainer]
	sender atomic.Pointer[actor.SenderContext]
}

func (state *consistentHashRouterState) SetSender(sender actor.SenderContext) {
	if sender == nil {
		state.sender.Store(nil)
		return
	}
	state.sender.Store(&sender)
}

func (state *consistentHashRouterState) SetRoutees(routees *actor.PIDSet) {
	// lookup from node name to PID
	hmc := &hashmapContainer{
		routeeMap: make(map[string]*actor.PID),
	}
	var nodes []string
	if routees != nil {
		nodes = make([]string, routees.Len())
		routees.ForEach(func(i int, pid *actor.PID) {
			nodeName := pid.Address + "@" + pid.Id
			nodes[i] = nodeName
			hmc.routeeMap[nodeName] = pid
		})
	}
	// initialize hashring for mapping message keys to node names
	hmc.hashring = hashring.New(nodes)
	state.hmc.Store(hmc)
}

func (state *consistentHashRouterState) GetRoutees() *actor.PIDSet {
	var routees actor.PIDSet
	hmc := state.hmc.Load()
	if hmc == nil {
		return &routees
	}
	for _, v := range hmc.routeeMap {
		routees.Add(v)
	}
	return &routees
}

func (state *consistentHashRouterState) RouteMessage(message interface{}) {
	_, uwpMsg, _ := actor.UnwrapEnvelope(message)
	switch msg := uwpMsg.(type) {
	case Hasher:
		key := msg.Hash()
		hmc := state.hmc.Load()
		if hmc == nil || hmc.hashring == nil {
			return
		}

		node, ok := hmc.hashring.GetNode(key)
		if !ok {
			log.Printf("[ROUTING] Consistent has router failed to derminate routee: %v", key)
			return
		}
		senderPtr := state.sender.Load()
		if routee, ok := hmc.routeeMap[node]; ok && senderPtr != nil && *senderPtr != nil {
			(*senderPtr).Send(routee, message)
		} else {
			log.Println("[ROUTING] Consistent router failed to resolve node", node)
		}
	default:
		log.Println("[ROUTING] Message must implement router.Hasher", msg)
	}
}

func (state *consistentHashRouterState) InvokeRouterManagementMessage(ManagementMessage, *actor.PID) {
}

// NewConsistentHashPool creates Props for a pool router using consistent hashing.
func NewConsistentHashPool(size int, opts ...actor.PropsOption) *actor.Props {
	return (&actor.Props{}).
		Configure(actor.WithSpawnFunc(spawner(&consistentHashPoolRouter{PoolRouter{PoolSize: size}}))).
		Configure(opts...)
}

// NewConsistentHashGroup creates Props for a group router using consistent hashing.
func NewConsistentHashGroup(routees ...*actor.PID) *actor.Props {
	return (&actor.Props{}).Configure(actor.WithSpawnFunc(spawner(&consistentHashGroupRouter{GroupRouter{Routees: actor.NewPIDSet(routees...)}})))
}

func (config *consistentHashPoolRouter) CreateRouterState() State {
	return &consistentHashRouterState{}
}

func (config *consistentHashGroupRouter) CreateRouterState() State {
	return &consistentHashRouterState{}
}
