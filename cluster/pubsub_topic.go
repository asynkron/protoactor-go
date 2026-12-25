package cluster

import (
	"context"
	"log/slog"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/asynkron/protoactor-go/remote"
	"golang.org/x/exp/maps"
)

// TopicActorKind identifies the virtual actor kind responsible for pubsub topics.
const TopicActorKind = "prototopic"

// TopicActor manages subscriptions and publishes messages for a topic.
type TopicActor struct {
	topic                string
	subscribers          map[subscriberKey]*SubscriberIdentity
	subscriptionStore    KeyValueStore[*Subscribers]
	topologySubscription *eventstream.Subscription
	shouldThrottle       actor.ShouldThrottle
	idleTimeoutSet       bool
	loaded               bool
	started              bool
	watchedAddresses     map[string]struct{}
}

// NewTopicActor creates a new TopicActor using the provided store and logger.
func NewTopicActor(store KeyValueStore[*Subscribers], logger *slog.Logger) *TopicActor {
	return &TopicActor{
		subscriptionStore: store,
		subscribers:       make(map[subscriberKey]*SubscriberIdentity),
		shouldThrottle: actor.NewThrottleWithLogger(logger, 10, time.Second, func(logger *slog.Logger, count int32) {
			logger.Info("[TopicActor] Throttled logs", slog.Int("count", int(count)))
		}),
	}
}

// Receive processes actor lifecycle and pub-sub messages.
func (t *TopicActor) Receive(c actor.Context) {
	switch msg := c.Message().(type) {
	case *actor.Started:
		t.onStarted(c)
	case *actor.Stopping, *actor.Restarting:
		t.onStopping(c)
	case *actor.ReceiveTimeout:
		t.onReceiveTimeout(c)
	case *actor.Terminated:
		t.onTerminated(c, msg)
	case *Initialize:
		t.onInitialize(c, msg)
	case *SubscribeRequest:
		t.onSubscribe(c, msg)
	case *UnsubscribeRequest:
		t.onUnsubscribe(c, msg)
	case *PubSubBatch:
		t.onPubSubBatch(c, msg)
	case *NotifyAboutFailingSubscribersRequest:
		t.onNotifyAboutFailingSubscribers(c, msg)
	case localClusterTopology:
		t.onClusterTopologyChanged(c, msg.ClusterTopology)
	case localEndpointTerminated:
		t.removeAddress(c, string(msg))
	}
}

func (t *TopicActor) onStarted(c actor.Context) {
	identity := GetClusterIdentity(c)
	if identity == nil || identity.Identity == "" {
		c.Logger().Error("Missing topic identity")
		c.Stop(c.Self())
		return
	}
	t.topic = identity.Identity
	root, self := c.ActorSystem().Root, c.Self()
	t.topologySubscription = c.ActorSystem().EventStream.Subscribe(func(evt any) {
		if topology, ok := evt.(*ClusterTopology); ok && topology != nil {
			root.Send(self, localClusterTopology{topology})
		}
		if endpoint, ok := evt.(*remote.EndpointTerminatedEvent); ok && endpoint != nil {
			root.Send(self, localEndpointTerminated(endpoint.Address))
		}
	})
	t.started = true
	t.loadSubscriptions(c.Logger())
	t.syncSubscriberWatches(c)
	c.Logger().Debug("Topic started", slog.String("topic", t.topic))
}

func (t *TopicActor) onStopping(c actor.Context) {
	t.started = false
	for address := range t.watchedAddresses {
		c.Unwatch(actor.NewPID(address, PubSubDeliveryName))
	}
	t.watchedAddresses = nil
	if t.topologySubscription != nil {
		c.ActorSystem().EventStream.Unsubscribe(t.topologySubscription)
		t.topologySubscription = nil
	}
}

func (t *TopicActor) onReceiveTimeout(c actor.Context) {
	c.Stop(c.Self())
}

func (t *TopicActor) onInitialize(c actor.Context, msg *Initialize) {
	if !t.idleTimeoutSet && msg.GetIdleTimeout() != nil {
		if duration := msg.IdleTimeout.AsDuration(); duration > 0 {
			c.SetReceiveTimeout(max(time.Second, duration))
			t.idleTimeoutSet = true
		}
	}
	c.Respond(&Acknowledge{})
}

// Group subscribers by destination so one request delivers a whole batch.
func (t *TopicActor) onPubSubBatch(c actor.Context, batch *PubSubBatch) {
	alreadyLoaded := t.loaded
	if batch == nil || !t.loadSubscriptions(c.Logger()) {
		c.Respond(&PublishResponse{Status: PublishStatus_Failed})
		return
	}
	if !alreadyLoaded {
		t.syncSubscriberWatches(c)
	}
	members := make(map[string][]*SubscriberIdentity)
	for _, identity := range t.subscribers {
		if pid := t.getPID(c, identity); pid != nil {
			members[pid.Address] = append(members[pid.Address], identity)
		}
	}
	for address, subscribers := range members {
		c.Send(actor.NewPID(address, PubSubDeliveryName), &DeliverBatchRequest{
			Subscribers: &Subscribers{Subscribers: subscribers},
			PubSubBatch: batch,
			Topic:       t.topic,
		})
	}
	c.Respond(&PublishResponse{})
}

// getPID returns the PID of the subscriber
func (t *TopicActor) getPID(c actor.Context, subscriber *SubscriberIdentity) *actor.PID {
	if pid := subscriber.GetPid(); pid != nil {
		return pid
	}

	identity := subscriber.GetClusterIdentity()
	cluster := GetCluster(c.ActorSystem())
	if identity == nil || cluster == nil {
		return nil
	}
	return cluster.Get(identity.Identity, identity.Kind)
}

// onNotifyAboutFailingSubscribers handles a NotifyAboutFailingSubscribersRequest message
func (t *TopicActor) onNotifyAboutFailingSubscribers(c actor.Context, msg *NotifyAboutFailingSubscribersRequest) {
	reports := msg.GetInvalidDeliveries()
	t.unsubscribeUnreachablePidSubscribers(c, reports)
	t.logDeliveryErrors(reports, c.Logger())
	c.Respond(&NotifyAboutFailingSubscribersResponse{})
}

// logDeliveryErrors logs the delivery errors in one log line
func (t *TopicActor) logDeliveryErrors(reports []*SubscriberDeliveryReport, logger *slog.Logger) {
	if len(reports) > 0 && t.shouldThrottle() == actor.Open {
		subscribers := make([]string, 0, len(reports))
		for _, report := range reports {
			if _, valid := subscriberKeyOf(report.GetSubscriber()); valid {
				subscribers = append(subscribers, report.Subscriber.String())
			}
		}
		if len(subscribers) == 0 {
			return
		}
		logger.Error("Topic following subscribers could not process the batch", slog.String("topic", t.topic), slog.Any("subscribers", subscribers))
	}
}

// unsubscribeUnreachablePidSubscribers deletes all subscribers that have a PID that is unreachable
func (t *TopicActor) unsubscribeUnreachablePidSubscribers(c actor.Context, allInvalidDeliveryReports []*SubscriberDeliveryReport) {
	subscribers := make([]subscriberKey, 0, len(allInvalidDeliveryReports))
	for _, r := range allInvalidDeliveryReports {
		if key, ok := subscriberKeyOf(r.GetSubscriber()); ok && key.address != "" && r.Status == DeliveryStatus_SubscriberNoLongerReachable {
			if sender := c.Sender(); sender != nil && sender.Address == key.address {
				subscribers = append(subscribers, key)
			}
		}
	}
	t.removeSubscribers(subscribers, c.Logger())
	t.syncSubscriberWatches(c)
}

// onClusterTopologyChanged handles a ClusterTopology message
func (t *TopicActor) onClusterTopologyChanged(ctx actor.Context, msg *ClusterTopology) {
	if len(msg.GetLeft()) > 0 {
		addressMap := make(map[string]struct{})
		for _, member := range msg.Left {
			if member != nil {
				addressMap[member.Address()] = struct{}{}
			}
		}

		subscribersThatLeft := make([]subscriberKey, 0, len(msg.Left))

		for key, identity := range t.subscribers {
			if pid := identity.GetPid(); pid != nil {
				if _, ok := addressMap[pid.Address]; ok {
					subscribersThatLeft = append(subscribersThatLeft, key)
				}
			}
		}
		t.removeSubscribers(subscribersThatLeft, ctx.Logger())
	}
	t.syncSubscriberWatches(ctx)
}

func (t *TopicActor) removeSubscribers(keys []subscriberKey, logger *slog.Logger) {
	if len(keys) == 0 || !t.loadSubscriptions(logger) {
		return
	}
	var removed []*SubscriberIdentity
	for _, key := range keys {
		if subscriber, ok := t.subscribers[key]; ok {
			removed = append(removed, subscriber)
			delete(t.subscribers, key)
		}
	}
	if len(removed) == 0 {
		return
	}
	if err := t.saveSubscriptionsInTopicActor(logger); err != nil {
		for _, subscriber := range removed {
			key, _ := subscriberKeyOf(subscriber)
			t.subscribers[key] = subscriber
		}
		return
	}
	if t.shouldThrottle() == actor.Open {
		logger.Warn("Topic removed unreachable subscribers", slog.String("topic", t.topic), slog.Int("count", len(removed)))
	}
}

// A client has a delivery actor but is absent from the member list. Retain
// persisted client PIDs until an explicit departure or failed delivery.
// Retry a failed load before accepting a write to avoid erasing saved state.
func (t *TopicActor) loadSubscriptions(logger *slog.Logger) bool {
	if t.loaded {
		return true
	}
	state, err := t.subscriptionStore.Get(context.Background(), t.topic)
	if err != nil {
		if t.shouldThrottle() == actor.Open {
			logger.Error("Error loading subscriptions", slog.String("topic", t.topic), slog.Any("error", err))
		}
		return false
	}
	for _, subscriber := range state.GetSubscribers() {
		if key, ok := subscriberKeyOf(subscriber); ok {
			t.subscribers[key] = subscriber
		}
	}
	t.loaded = true
	return true
}

func (t *TopicActor) saveSubscriptionsInTopicActor(logger *slog.Logger) error {
	subscribers := &Subscribers{Subscribers: maps.Values(t.subscribers)}
	err := t.subscriptionStore.Set(context.Background(), t.topic, subscribers)
	if err != nil && t.shouldThrottle() == actor.Open {
		logger.Error("Error saving subscriptions", slog.String("topic", t.topic), slog.Any("error", err))
	}
	return err
}

func (t *TopicActor) onUnsubscribe(c actor.Context, msg *UnsubscribeRequest) {
	key, ok := subscriberKeyOf(msg.GetSubscriber())
	if !ok {
		c.Respond(NewGrainErrorResponse(ErrorReason_INVALID_ARGUMENT, "invalid subscriber"))
		return
	}
	if !t.loadSubscriptions(c.Logger()) {
		c.Respond(NewGrainErrorResponse(ErrorReason_UNAVAILABLE, "could not load subscriptions"))
		return
	}
	if previous, found := t.subscribers[key]; found {
		delete(t.subscribers, key)
		if err := t.saveSubscriptionsInTopicActor(c.Logger()); err != nil {
			t.subscribers[key] = previous
			c.Respond(NewGrainErrorResponse(ErrorReason_UNAVAILABLE, "could not remove subscription"))
			return
		}
	}
	t.syncSubscriberWatches(c)
	c.Respond(&UnsubscribeResponse{})
}

func (t *TopicActor) onSubscribe(c actor.Context, msg *SubscribeRequest) {
	key, ok := subscriberKeyOf(msg.GetSubscriber())
	if !ok {
		c.Respond(NewGrainErrorResponse(ErrorReason_INVALID_ARGUMENT, "invalid subscriber"))
		return
	}
	if key.address != "" && !canSubscribeAt(c, key.address) {
		c.Respond(NewGrainErrorResponse(ErrorReason_PERMISSION_DENIED, "unknown subscriber address"))
		return
	}
	if !t.loadSubscriptions(c.Logger()) {
		c.Respond(NewGrainErrorResponse(ErrorReason_UNAVAILABLE, "could not load subscriptions"))
		return
	}
	if _, found := t.subscribers[key]; !found {
		t.subscribers[key] = msg.Subscriber
		if err := t.saveSubscriptionsInTopicActor(c.Logger()); err != nil {
			delete(t.subscribers, key)
			c.Respond(NewGrainErrorResponse(ErrorReason_UNAVAILABLE, "could not save subscription"))
			return
		}
	}
	t.syncSubscriberWatches(c)
	c.Respond(&SubscribeResponse{})
}

// syncSubscriberWatches follows the delivery actors of remote clients. Cluster
// members have their own removal signal through the topology.
func (t *TopicActor) syncSubscriberWatches(ctx actor.Context) {
	if !t.started || !t.loaded {
		return
	}
	system := ctx.ActorSystem()
	cluster := GetCluster(system)
	addresses := make(map[string]struct{}, len(t.watchedAddresses))
	for key := range t.subscribers {
		if key.address != "" && key.address != system.Address() {
			addresses[key.address] = struct{}{}
		}
	}
	for address := range addresses {
		if cluster != nil && cluster.MemberList != nil && cluster.memberIDAt(address) != "" {
			delete(addresses, address)
			continue
		}
		if _, watched := t.watchedAddresses[address]; !watched {
			ctx.Watch(actor.NewPID(address, PubSubDeliveryName))
		}
	}
	for address := range t.watchedAddresses {
		if _, subscribed := addresses[address]; !subscribed {
			ctx.Unwatch(actor.NewPID(address, PubSubDeliveryName))
		}
	}
	t.watchedAddresses = addresses
}

func (t *TopicActor) onTerminated(ctx actor.Context, msg *actor.Terminated) {
	pid := msg.GetWho()
	if pid != nil && pid.Id == PubSubDeliveryName && msg.GetWhy() == actor.TerminatedReason_AddressTerminated {
		t.removeAddress(ctx, pid.Address)
	}
}

// A graceful client may stop its delivery actor and clear the watch before
// closing the connection, so the endpoint event also reaches the topic.
type localEndpointTerminated string

func (t *TopicActor) removeAddress(ctx actor.Context, address string) {
	if _, watched := t.watchedAddresses[address]; !watched {
		return
	}
	delete(t.watchedAddresses, address)
	if t.started {
		cluster := GetCluster(ctx.ActorSystem())
		if cluster != nil && cluster.MemberList != nil && cluster.memberIDAt(address) != "" {
			return
		}
	}
	var keys []subscriberKey
	for key := range t.subscribers {
		if key.address == address {
			keys = append(keys, key)
		}
	}
	t.removeSubscribers(keys, ctx.Logger())
	t.syncSubscriberWatches(ctx)
}

// Clients may register PIDs at their own address. A separate destination
// must belong to this node or a member in the provider's current snapshot.
func canSubscribeAt(c actor.Context, address string) bool {
	if sender := c.Sender(); sender != nil && sender.Address == address {
		return true
	}
	system := c.ActorSystem()
	if address == system.Address() {
		return true
	}
	cluster := GetCluster(system)
	return cluster != nil && cluster.MemberList != nil && cluster.memberIDAt(address) != ""
}

// Address distinguishes a PID from a virtual identity. Keep each field
// separate to avoid collisions between dotted IDs and provider addresses.
type subscriberKey struct {
	address   string
	id        string
	requestID uint32
	kind      string
}

func subscriberKeyOf(subscriber *SubscriberIdentity) (subscriberKey, bool) {
	switch identity := subscriber.GetIdentity().(type) {
	case *SubscriberIdentity_Pid:
		if identity != nil && identity.Pid.GetId() != "" && identity.Pid.Address != "" {
			pid := identity.Pid
			return subscriberKey{address: pid.Address, id: pid.Id, requestID: pid.RequestId}, true
		}
	case *SubscriberIdentity_ClusterIdentity:
		if identity != nil && identity.ClusterIdentity.GetIdentity() != "" && identity.ClusterIdentity.Kind != "" {
			ci := identity.ClusterIdentity
			return subscriberKey{id: ci.Identity, kind: ci.Kind}, true
		}
	}
	return subscriberKey{}, false
}
