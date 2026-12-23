package cluster

import (
	"log/slog"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
)

// PubSubMemberDeliveryActor delivers batches and reports subscriber failures to the topic.
type PubSubMemberDeliveryActor struct {
	subscriberTimeout time.Duration
	shouldThrottle    actor.ShouldThrottle
}

// NewPubSubMemberDeliveryActor creates a member-local batch delivery actor.
func NewPubSubMemberDeliveryActor(subscriberTimeout time.Duration, logger *slog.Logger) *PubSubMemberDeliveryActor {
	return &PubSubMemberDeliveryActor{
		subscriberTimeout: subscriberTimeout,
		shouldThrottle: actor.NewThrottleWithLogger(logger, 10, time.Second, func(logger *slog.Logger, i int32) {
			logger.Warn("[PubSubMemberDeliveryActor] Throttled logs", slog.Int("count", int(i)))
		}),
	}
}

// Receive delivers a batch to its subscribers and collects delivery reports.
func (p *PubSubMemberDeliveryActor) Receive(c actor.Context) {
	if batch, ok := c.Message().(*DeliverBatchRequest); ok {
		if batch == nil || batch.PubSubBatch == nil || batch.Subscribers == nil {
			return
		}
		topicBatch := &PubSubAutoRespondBatch{Envelopes: batch.PubSubBatch.Envelopes}
		subscribers := batch.Subscribers.Subscribers

		var invalidDeliveries []*SubscriberDeliveryReport

		type futureWithIdentity struct {
			future   actor.Future
			identity *SubscriberIdentity
		}
		pending := make([]futureWithIdentity, 0, len(subscribers))
		for _, identity := range subscribers {
			if future := p.DeliverBatch(c, topicBatch, identity); future != nil {
				pending = append(pending, futureWithIdentity{future: future, identity: identity})
			}
		}

		for _, delivery := range pending {
			_, err := delivery.future.Result()
			identityLog := func(err error) {
				if p.shouldThrottle() == actor.Open {
					if pid := delivery.identity.GetPid(); pid != nil {
						c.Logger().Error("Pub-sub message failed to deliver to PID", slog.String("pid", pid.String()), slog.Any("error", err))
					} else if identity := delivery.identity.GetClusterIdentity(); identity != nil {
						c.Logger().Error("Pub-sub message failed to deliver to cluster identity", slog.String("cluster identity", identity.String()), slog.Any("error", err))
					}
				}
			}

			status := DeliveryStatus_Delivered
			if err != nil {
				switch err {
				case actor.ErrTimeout, remote.ErrTimeout:
					identityLog(err)
					status = DeliveryStatus_Timeout
				case actor.ErrDeadLetter, remote.ErrDeadLetter:
					identityLog(err)
					status = DeliveryStatus_SubscriberNoLongerReachable
				default:
					identityLog(err)
					status = DeliveryStatus_OtherError
				}
			}
			if status != DeliveryStatus_Delivered {
				invalidDeliveries = append(invalidDeliveries, &SubscriberDeliveryReport{Status: status, Subscriber: delivery.identity})
			}
		}

		if len(invalidDeliveries) > 0 {
			cluster := GetCluster(c.ActorSystem())
			if cluster != nil && batch.Topic != "" && !cluster.ActorSystem.IsStopped() {
				// The topic owns cleanup. Its reply need not block delivery of the next batch.
				_, _ = cluster.RequestFuture(batch.Topic, TopicActorKind, &NotifyAboutFailingSubscribersRequest{InvalidDeliveries: invalidDeliveries})
			}
		}
	}
}

// DeliverBatch delivers PubSubAutoRespondBatch to SubscriberIdentity.
func (p *PubSubMemberDeliveryActor) DeliverBatch(c actor.Context, batch *PubSubAutoRespondBatch, s *SubscriberIdentity) actor.Future {
	if _, valid := subscriberKeyOf(s); !valid || batch == nil {
		return nil
	}
	if pid := s.GetPid(); pid != nil {
		return p.DeliverToPid(c, batch, pid)
	}
	if ci := s.GetClusterIdentity(); ci != nil {
		return p.DeliverToClusterIdentity(c, batch, ci)
	}
	return nil
}

// DeliverToPid delivers a batch only to a PID on this actor system.
func (p *PubSubMemberDeliveryActor) DeliverToPid(c actor.Context, batch *PubSubAutoRespondBatch, pid *actor.PID) actor.Future {
	if batch == nil || pid == nil || pid.Id == "" || pid.Address != c.ActorSystem().Address() {
		return nil
	}
	return c.RequestFuture(pid, batch, p.subscriberTimeout)
}

// DeliverToClusterIdentity delivers PubSubAutoRespondBatch to ClusterIdentity.
func (p *PubSubMemberDeliveryActor) DeliverToClusterIdentity(c actor.Context, batch *PubSubAutoRespondBatch, ci *ClusterIdentity) actor.Future {
	cluster := GetCluster(c.ActorSystem())
	if cluster == nil || batch == nil || ci == nil || ci.Identity == "" || ci.Kind == "" {
		return nil
	}
	pid := cluster.Get(ci.Identity, ci.Kind)
	if pid == nil {
		return nil
	}
	return c.RequestFuture(pid, batch, p.subscriberTimeout)
}
