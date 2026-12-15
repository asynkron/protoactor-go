package router

import (
	"sync"

	"github.com/asynkron/protoactor-go/actor"
)

// RouterType distinguishes between group and pool routers.
type RouterType int

const (
	// GroupRouterType routes messages to externally managed routees.
	GroupRouterType RouterType = iota
	// PoolRouterType spawns and supervises its own pool of routees.
	PoolRouterType
)

// RouterConfig defines configuration and lifecycle hooks for a router.
type RouterConfig interface {
	RouterType() RouterType
	OnStarted(actor.Context, *actor.Props, State)
	CreateRouterState() State
}

// GroupRouter configures a router with an explicit set of routees.
type GroupRouter struct {
	Routees *actor.PIDSet
}

// PoolRouter configures a router that spawns PoolSize child routees.
type PoolRouter struct {
	PoolSize int
}

// OnStarted watches configured group routees and initializes router state.
func (config *GroupRouter) OnStarted(context actor.Context, _ *actor.Props, state State) {
	routees := config.Routees
	if routees == nil {
		routees = actor.NewPIDSet()
	}
	routees.ForEach(func(_ int, pid *actor.PID) {
		context.Watch(pid)
	})
	if sys := context.ActorSystem(); sys != nil {
		state.SetSender(actor.NewRootContext(sys, nil))
	} else {
		state.SetSender(context)
	}
	state.SetRoutees(routees)
}

// RouterType returns GroupRouterType.
func (config *GroupRouter) RouterType() RouterType {
	return GroupRouterType
}

// OnStarted spawns pool routees and initializes router state.
func (config *PoolRouter) OnStarted(context actor.Context, props *actor.Props, state State) {
	var routees actor.PIDSet
	for i := 0; i < config.PoolSize; i++ {
		routees.Add(context.Spawn(props))
	}
	if sys := context.ActorSystem(); sys != nil {
		state.SetSender(actor.NewRootContext(sys, nil))
	} else {
		state.SetSender(context)
	}
	state.SetRoutees(&routees)
}

// RouterType returns PoolRouterType.
func (config *PoolRouter) RouterType() RouterType {
	return PoolRouterType
}

func spawner(config RouterConfig) actor.SpawnFunc {
	return func(actorSystem *actor.ActorSystem, id string, props *actor.Props, parentContext actor.SpawnerContext) (*actor.PID, error) {
		return spawn(actorSystem, id, config, props, parentContext)
	}
}

func spawn(actorSystem *actor.ActorSystem, id string, config RouterConfig, props *actor.Props, parentContext actor.SpawnerContext) (*actor.PID, error) {
	ref := &process{
		actorSystem: actorSystem,
		state:       config.CreateRouterState(),
		parent:      parentContext.Self(),
	}
	if ref.state != nil {
		ref.state.SetSender(actor.NewRootContext(actorSystem, nil))
	}
	proxy, absent := actorSystem.ProcessRegistry.Add(ref, id)
	if !absent {
		return proxy, actor.ErrNameExists
	}

	pc := *props
	pc.Configure(actor.WithSpawnFunc(nil))

	wg := &sync.WaitGroup{}
	wg.Add(1)

	var producer actor.Producer
	if config.RouterType() == GroupRouterType {
		producer = func() actor.Actor {
			return &groupRouterActor{
				props:  &pc,
				config: config,
				state:  ref.state,
				wg:     wg,
			}
		}
	} else {
		producer = func() actor.Actor {
			return &poolRouterActor{
				props:  &pc,
				config: config,
				state:  ref.state,
				wg:     wg,
			}
		}
	}

	routerPID, err := actor.DefaultSpawner(actorSystem, id+"/router", actor.PropsFromProducer(producer), parentContext)
	if err != nil {
		actorSystem.ProcessRegistry.Remove(proxy)
		return nil, err
	}
	ref.router.Store(routerPID)
	wg.Wait() // wait for routerActor to start

	return proxy, nil
}
