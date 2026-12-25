package remote

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/eventstream"
)

type endpointLazy struct {
	peerID   string // protected by manager.peersMu
	unloaded atomic.Bool
	once     sync.Once
	endpoint atomic.Value
	manager  *endpointManager
	address  string
}

// newEndpointLazy creates an endpoint that connects to the remote address on first use.
func newEndpointLazy(em *endpointManager, address string) *endpointLazy {
	return &endpointLazy{
		manager: em,
		address: address,
	}
}

func (el *endpointLazy) connect() {
	el.manager.remote.actorSystem.Logger().Debug("connecting to remote address", slog.String("address", el.address))
	em := el.manager
	if em.stopped.Load() {
		return
	}
	system := em.remote.actorSystem
	response, err := system.Root.RequestFuture(em.endpointSupervisor, el, -1).Result()
	if err != nil {
		system.Logger().Error("failed to connect to remote address", slog.String("address", el.address), slog.Any("error", err))
		return
	}
	ep, ok := response.(*endpoint)
	if !ok || ep == nil {
		system.Logger().Error("unexpected response when connecting to remote address", slog.String("address", el.address), slog.Any("response", response))
		return
	}
	el.Set(ep)
}

func (el *endpointLazy) Set(ep *endpoint) {
	el.endpoint.Store(ep)
}

func (el *endpointLazy) Get() *endpoint {
	el.once.Do(el.connect)
	ep, _ := el.endpoint.Load().(*endpoint)
	return ep
}

// setPeerID indexes all addresses used to reach a peer. Termination delivery
// reads snapshots outside the lock, so never overwrite an existing slice.
func (el *endpointLazy) setPeerID(id string) {
	em := el.manager
	em.peersMu.Lock()
	defer em.peersMu.Unlock()
	if el.peerID == id || em.stopped.Load() {
		return
	}
	if old := el.peerID; old != "" {
		peers := em.peers[old]
		if len(peers) == 1 {
			delete(em.peers, old)
		} else {
			i := slices.Index(peers, el)
			em.peers[old] = slices.Delete(slices.Clone(peers), i, i+1)
		}
		el.peerID = ""
	}
	if id != "" && !el.unloaded.Load() {
		el.peerID = id
		em.peers[id] = append(em.peers[id], el)
	}
}

type endpoint struct {
	writer  *actor.PID
	watcher *actor.PID
}

func (ep *endpoint) Address() string {
	return ep.watcher.GetAddress()
}

type endpointManager struct {
	ctx                       context.Context
	cancel                    context.CancelFunc
	connections               *sync.Map
	peersMu                   sync.RWMutex
	peers                     map[string][]*endpointLazy
	remote                    *Remote
	endpointSub               *eventstream.Subscription
	endpointSupervisor        *actor.PID
	activator                 *actor.PID
	stopped                   atomic.Bool
	endpointReaderConnections *sync.Map
}

func newEndpointManager(r *Remote) *endpointManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &endpointManager{
		ctx:                       ctx,
		cancel:                    cancel,
		connections:               &sync.Map{},
		peers:                     make(map[string][]*endpointLazy),
		remote:                    r,
		endpointReaderConnections: &sync.Map{},
	}
}

func (em *endpointManager) start() {
	eventStream := em.remote.actorSystem.EventStream
	em.endpointSub = eventStream.
		SubscribeWithPredicate(em.endpointEvent, func(m interface{}) bool {
			switch m.(type) {
			case *EndpointTerminatedEvent, *EndpointConnectedEvent:
				return true
			}
			return false
		})
	em.startActivator()
	em.startSupervisor()

	if err := em.waiting(3 * time.Second); err != nil {
		panic(err)
	}

	em.remote.Logger().Info("Started EndpointManager")
}

func (em *endpointManager) waiting(timeout time.Duration) error {
	ctx := em.remote.actorSystem.Root
	if _, err := ctx.RequestFuture(em.activator, &Ping{}, timeout).Result(); err != nil {
		return err
	}
	return nil
}

func (em *endpointManager) stop() {
	if !em.stopped.CompareAndSwap(false, true) {
		return
	}
	em.cancel()
	r := em.remote
	if em.endpointSub != nil {
		r.actorSystem.EventStream.Unsubscribe(em.endpointSub)
		em.endpointSub = nil
	}
	if err := em.stopActivator(); err != nil {
		em.remote.Logger().Error("stop endpoint activator failed", slog.Any("error", err))
	}
	if err := em.stopSupervisor(); err != nil {
		em.remote.Logger().Error("stop endpoint supervisor failed", slog.Any("error", err))
	}
	em.connections.Clear()
	em.peersMu.Lock()
	clear(em.peers)
	em.peersMu.Unlock()
	if em.endpointReaderConnections != nil {
		em.endpointReaderConnections.Range(func(key interface{}, value interface{}) bool {
			if rs, ok := value.(*readerStream); ok {
				rs.notifyDisconnect()
			}
			em.endpointReaderConnections.Delete(key)
			return true
		})
	}
	em.remote.Logger().Info("Stopped EndpointManager")
}

func (em *endpointManager) startActivator() {
	p := newActivatorActor(em.remote)
	props := actor.PropsFromProducer(p, actor.WithGuardian(actor.RestartingSupervisorStrategy()))
	pid, err := em.remote.actorSystem.Root.SpawnNamed(props, "activator")
	if err != nil {
		panic(err)
	}
	em.activator = pid
}

func (em *endpointManager) stopActivator() error {
	return em.remote.actorSystem.Root.StopFuture(em.activator).Wait()
}

func (em *endpointManager) startSupervisor() {
	r := em.remote
	props := actor.PropsFromProducer(func() actor.Actor {
		return newEndpointSupervisor(r)
	},
		actor.WithGuardian(actor.RestartingSupervisorStrategy()),
		actor.WithSupervisor(actor.RestartingSupervisorStrategy()),
		actor.WithDispatcher(actor.NewSynchronizedDispatcher(300)))

	pid, err := r.actorSystem.Root.SpawnNamed(props, "EndpointSupervisor")
	if err != nil {
		panic(err)
	}
	em.endpointSupervisor = pid
}

func (em *endpointManager) stopSupervisor() error {
	r := em.remote
	return r.actorSystem.Root.StopFuture(em.endpointSupervisor).Wait()
}

func (em *endpointManager) endpointEvent(event interface{}) {
	if em.stopped.Load() {
		return
	}
	switch msg := event.(type) {
	case *EndpointTerminatedEvent:
		em.remote.Logger().Debug("EndpointManager received endpoint terminated event, removing endpoint", slog.Any("message", event))
		em.removeEndpoint(msg)
	case *EndpointConnectedEvent:
		// A delayed connection notification must not create another endpoint.
		entry, ok := em.connections.Load(msg.Address)
		if !ok {
			return
		}
		lazy := entry.(*endpointLazy)
		if (msg.endpoint != nil && msg.endpoint != lazy) || lazy.unloaded.Load() {
			return
		}
		endpoint := lazy.Get()
		if endpoint == nil {
			em.remote.Logger().Error("EndpointManager failed to handle endpoint connected event", slog.String("address", msg.Address))
			return
		}
		em.remote.actorSystem.Root.Send(endpoint.watcher, msg)
	}
}

func (em *endpointManager) remoteTerminate(msg *remoteTerminate, peer *ServerConnection) {
	if em.stopped.Load() || msg == nil || msg.Watchee == nil || msg.Watcher == nil {
		return
	}
	// A peer reports its advertised address, even for watches registered via
	// another address. Each watcher checks its own active registrations.
	em.peersMu.RLock()
	var endpoints []*endpointLazy
	if peer.GetAddress() == msg.Watchee.Address {
		endpoints = em.peers[peer.GetMemberId()]
	}
	// A peer that omitted its ID on the outbound handshake can only be
	// matched by the exact address. Never accept a known, different ID.
	if entry, ok := em.connections.Load(msg.Watchee.Address); ok {
		lazy := entry.(*endpointLazy)
		if lazy.peerID == "" || (len(endpoints) == 0 && lazy.peerID == peer.GetMemberId()) {
			endpoints = append(slices.Clone(endpoints), lazy)
		}
	}
	em.peersMu.RUnlock()
	for _, lazy := range endpoints {
		ep, _ := lazy.endpoint.Load().(*endpoint)
		if ep == nil || lazy.unloaded.Load() {
			continue
		}
		if lazy.address == msg.Watchee.Address {
			em.remote.actorSystem.Root.Send(ep.watcher, msg)
		} else {
			watchee := actor.NewPID(lazy.address, msg.Watchee.Id)
			watchee.RequestId = msg.Watchee.RequestId
			em.remote.actorSystem.Root.Send(ep.watcher, &remoteTerminate{Watcher: msg.Watcher, Watchee: watchee})
		}
	}
}

func (em *endpointManager) remoteDeliver(msg *remoteDeliver) {
	if msg == nil || msg.target == nil {
		return
	}
	system := em.remote.actorSystem
	endpoint := em.ensureConnected(msg.target.Address)
	if endpoint == nil {
		if watch, ok := msg.message.(*actor.Watch); ok && watch.GetWatcher() != nil {
			if ref, found := system.ProcessRegistry.GetLocal(watch.Watcher.Id); found {
				ref.SendSystemMessage(watch.Watcher, &actor.Terminated{Who: msg.target, Why: actor.TerminatedReason_AddressTerminated})
			}
			return
		}
		system.EventStream.Publish(&actor.DeadLetterEvent{
			PID:     msg.target,
			Message: msg.message,
			Sender:  msg.sender,
		})
		return
	}
	// Both SendMessage and ordinary system messages arrive here. Queue the
	// local registration before any reply can arrive, and put the original
	// Watch on the same writer as a following Stop to preserve their order.
	switch command := msg.message.(type) {
	case *actor.Watch:
		if command.GetWatcher() == nil {
			return
		}
		system.Root.Send(endpoint.watcher, &remoteWatch{Watcher: command.Watcher, Watchee: msg.target})
	case *actor.Unwatch:
		if command.GetWatcher() == nil {
			return
		}
		system.Root.Send(endpoint.watcher, &remoteUnwatch{Watcher: command.Watcher, Watchee: msg.target})
	}
	system.Root.Send(endpoint.writer, msg)
}

func (em *endpointManager) ensureConnected(address string) *endpoint {
	if em.stopped.Load() {
		return nil
	}
	e, ok := em.connections.Load(address)
	if !ok {
		el := newEndpointLazy(em, address)
		e, _ = em.connections.LoadOrStore(address, el)
	}
	el := e.(*endpointLazy)
	ep := el.Get()
	if ep == nil || em.stopped.Load() || el.unloaded.Load() {
		em.connections.CompareAndDelete(address, el)
		return nil
	}
	return ep
}

func (em *endpointManager) removeEndpoint(msg *EndpointTerminatedEvent) {
	v, ok := em.connections.Load(msg.Address)
	if ok {
		lazy := v.(*endpointLazy)
		if msg.endpoint != nil && msg.endpoint != lazy {
			return
		}
		if lazy.unloaded.CompareAndSwap(false, true) {
			lazy.setPeerID("")
			em.connections.CompareAndDelete(msg.Address, lazy)
			ep := lazy.Get()
			if ep == nil {
				return
			}
			em.remote.Logger().Debug("Sending EndpointTerminatedEvent to EndpointWatcher and EndpointWriter", slog.String("address", msg.Address))
			em.remote.actorSystem.Root.Send(ep.watcher, msg)
			em.remote.actorSystem.Root.Send(ep.writer, msg)
		}
	}
}

type endpointSupervisor struct {
	remote *Remote
}

func newEndpointSupervisor(remote *Remote) actor.Actor {
	return &endpointSupervisor{
		remote: remote,
	}
}

func (state *endpointSupervisor) Receive(ctx actor.Context) {
	if lazy, ok := ctx.Message().(*endpointLazy); ok {
		address := lazy.address
		ctx.Logger().Debug("EndpointSupervisor spawning EndpointWriter and EndpointWatcher", slog.String("address", address))
		e := &endpoint{
			writer:  state.spawnEndpointWriter(state.remote, lazy, ctx),
			watcher: state.spawnEndpointWatcher(state.remote, address, ctx),
		}
		ctx.Logger().Debug("id", slog.String("ewr", e.writer.Id), slog.String("ewa", e.watcher.Id))
		ctx.Respond(e)
	}
}

func (state *endpointSupervisor) HandleFailure(actorSystem *actor.ActorSystem, supervisor actor.Supervisor, child *actor.PID, _ *actor.RestartStatistics, reason interface{}, message interface{}) {
	actorSystem.Logger().Debug("EndpointSupervisor handling failure", slog.Any("reason", reason), slog.Any("message", message))
	// use restart will cause a start loop, just stop it for now
	// supervisor.RestartChildren(child)

	// TODO: an extra stop is sent to the deadletter caused by EndpointTerminatedEvent
	supervisor.StopChildren(child)
}

func (state *endpointSupervisor) spawnEndpointWriter(remote *Remote, lazy *endpointLazy, ctx actor.Context) *actor.PID {
	props := actor.
		PropsFromProducer(endpointWriterProducer(remote, lazy, remote.config),
			actor.WithMailbox(endpointWriterMailboxProducer(remote.config.EndpointWriterBatchSize, remote.config.EndpointWriterQueueSize)))
	pid := ctx.Spawn(props)
	return pid
}

func (state *endpointSupervisor) spawnEndpointWatcher(remote *Remote, address string, ctx actor.Context) *actor.PID {
	props := actor.
		PropsFromProducer(newEndpointWatcher(remote, address))
	pid := ctx.Spawn(props)
	return pid
}
