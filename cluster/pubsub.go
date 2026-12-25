package cluster

import (
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/extensions"
)

// PubSubDeliveryName is the member-local actor name used for pubsub delivery.
const PubSubDeliveryName = "$pubsub-delivery"

var pubsubExtensionID = extensions.NextExtensionID()

// PubSub registers and starts the cluster's member-local delivery actor.
type PubSub struct {
	cluster  *Cluster
	delivery *actor.PID
}

// NewPubSub creates and registers the cluster's pubsub extension.
func NewPubSub(cluster *Cluster) *PubSub {
	p := &PubSub{
		cluster: cluster,
	}
	cluster.ActorSystem.Extensions.Register(p)
	return p
}

// Start registers the member-local delivery actor.
func (p *PubSub) Start() {
	props := actor.PropsFromProducer(func() actor.Actor {
		return NewPubSubMemberDeliveryActor(p.cluster.Config.PubSubConfig.SubscriberTimeout, p.cluster.Logger())
	})
	pid, err := p.cluster.ActorSystem.Root.SpawnNamed(props, PubSubDeliveryName)
	if err != nil {
		panic(err) // let it crash
	}
	p.delivery = pid
	p.cluster.Logger().Info("Started Cluster PubSub")
}

func (p *PubSub) stop() {
	if p.delivery != nil {
		_ = p.cluster.ActorSystem.Root.StopFuture(p.delivery).Wait()
	}
}

// ExtensionID returns the pubsub actor-system extension identifier.
func (p *PubSub) ExtensionID() extensions.ExtensionID {
	return pubsubExtensionID
}

// PubSubConfig configures subscriber delivery timeouts.
// Topics use an empty subscription store by default. To retain subscriptions
// across activations, register TopicActorKind with WithKinds and construct the
// topic actor with NewTopicActor and a shared KeyValueStore.
type PubSubConfig struct {
	// SubscriberTimeout is how long the delivery actor waits for a
	// subscriber's acknowledgement of a batch. It defaults to five seconds.
	SubscriberTimeout time.Duration
}

func newPubSubConfig() *PubSubConfig {
	return &PubSubConfig{
		SubscriberTimeout: 5 * time.Second,
	}
}

// GetPubSub returns the PubSub extension, or nil if none is registered.
func GetPubSub(system *actor.ActorSystem) *PubSub {
	if system == nil || system.Extensions == nil {
		return nil
	}
	pubsub, _ := system.Extensions.Get(pubsubExtensionID).(*PubSub)
	return pubsub
}
