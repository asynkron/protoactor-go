package cluster

import (
	"log/slog"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
)

const maxConcurrentFailureNotifications = 16

type PubSubMemberDeliveryActor struct {
	subscriberTimeout time.Duration
	shouldThrottle    actor.ShouldThrottle
	notifySem         chan struct{}
}

func NewPubSubMemberDeliveryActor(subscriberTimeout time.Duration, logger *slog.Logger) *PubSubMemberDeliveryActor {
	return &PubSubMemberDeliveryActor{
		subscriberTimeout: subscriberTimeout,
		shouldThrottle: actor.NewThrottleWithLogger(logger, 10, time.Second, func(logger *slog.Logger, i int32) {
			logger.Warn("[PubSubMemberDeliveryActor] Throttled logs", slog.Int("count", int(i)))
		}),
		notifySem: make(chan struct{}, maxConcurrentFailureNotifications),
	}
}

func (p *PubSubMemberDeliveryActor) Receive(c actor.Context) {
	if batch, ok := c.Message().(*DeliverBatchRequest); ok {
		if batch == nil || batch.PubSubBatch == nil || batch.Subscribers == nil {
			return
		}
		topicBatch := &PubSubAutoRespondBatch{Envelopes: batch.PubSubBatch.Envelopes}
		siList := batch.Subscribers.Subscribers

		invalidDeliveries := make([]*SubscriberDeliveryReport, 0, len(siList))

		type futureWithIdentity struct {
			future   actor.Future
			identity *SubscriberIdentity
		}
		futureList := make([]futureWithIdentity, 0, len(siList))
		for _, identity := range siList {
			if identity == nil {
				continue
			}
			f := p.DeliverBatch(c, topicBatch, identity)
			if f != nil {
				futureList = append(futureList, futureWithIdentity{future: f, identity: identity})
			}
		}

		for _, fWithIdentity := range futureList {
			_, err := fWithIdentity.future.Result()
			identityLog := func(err error) {
				if p.shouldThrottle() == actor.Open {
					if fWithIdentity.identity.GetPid() != nil {
						c.Logger().Error("Pub-sub message failed to deliver to PID", slog.String("pid", fWithIdentity.identity.GetPid().String()), slog.Any("error", err))
					} else if fWithIdentity.identity.GetClusterIdentity() != nil {
						c.Logger().Error("Pub-sub message failed to deliver to cluster identity", slog.String("cluster identity", fWithIdentity.identity.GetClusterIdentity().String()), slog.Any("error", err))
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
				invalidDeliveries = append(invalidDeliveries, &SubscriberDeliveryReport{Status: status, Subscriber: fWithIdentity.identity})
			}
		}

		if len(invalidDeliveries) > 0 && batch.Topic != "" && !c.ActorSystem().IsStopped() {
			cluster := GetCluster(c.ActorSystem())
			if cluster != nil {
				// Bound concurrent asynchronous notifications so sustained subscriber failures
				// cannot spawn unbounded goroutines or block the delivery actor mailbox.
				select {
				case p.notifySem <- struct{}{}:
					topic := batch.Topic
					go func() {
						defer func() { <-p.notifySem }()
						if cluster.ActorSystem.IsStopped() {
							return
						}
						_, _ = cluster.Request(topic, TopicActorKind, &NotifyAboutFailingSubscribersRequest{InvalidDeliveries: invalidDeliveries}, WithRetryCount(1))
					}()
				default:
					if p.shouldThrottle() == actor.Open {
						c.Logger().Warn("PubSubMemberDeliveryActor dropped failing-subscriber notification: concurrency limit reached", slog.String("topic", batch.Topic))
					}
				}
			}
		}
	}
}

// DeliverBatch delivers PubSubAutoRespondBatch to SubscriberIdentity.
func (p *PubSubMemberDeliveryActor) DeliverBatch(c actor.Context, batch *PubSubAutoRespondBatch, s *SubscriberIdentity) actor.Future {
	if s == nil {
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

// DeliverToPid delivers PubSubAutoRespondBatch to a local PID on this member.
func (p *PubSubMemberDeliveryActor) DeliverToPid(c actor.Context, batch *PubSubAutoRespondBatch, pid *actor.PID) actor.Future {
	if pid == nil {
		return nil
	}
	localAddr := c.ActorSystem().Address()
	if pid.Address != "" && localAddr != "" && pid.Address != localAddr {
		if p.shouldThrottle() == actor.Open {
			c.Logger().Warn("PubSubMemberDeliveryActor refused to deliver to non-local PID",
				slog.String("pid", pid.String()), slog.String("localAddress", localAddr))
		}
		return nil
	}
	return c.RequestFuture(pid, batch, p.subscriberTimeout)
}

// DeliverToClusterIdentity delivers PubSubAutoRespondBatch to ClusterIdentity.
func (p *PubSubMemberDeliveryActor) DeliverToClusterIdentity(c actor.Context, batch *PubSubAutoRespondBatch, ci *ClusterIdentity) actor.Future {
	if ci == nil {
		return nil
	}
	cluster := GetCluster(c.ActorSystem())
	if cluster == nil {
		return nil
	}
	pid := cluster.Get(ci.Identity, ci.Kind)
	if pid == nil {
		return nil
	}
	return c.RequestFuture(pid, batch, p.subscriberTimeout)
}
