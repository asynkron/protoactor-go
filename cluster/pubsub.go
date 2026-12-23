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
type PubSubConfig struct {
	// SubscriberTimeout is a timeout used when delivering a message batch to a subscriber. Default is 5s.
	//
	// This value gets rounded to seconds for optimization of cancellation token creation. Note that internally,
	// cluster request is used to deliver messages to ClusterIdentity subscribers.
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
