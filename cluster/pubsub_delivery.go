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
		shouldThrottle: actor.NewThrottleWithLogger(logger, 10, time.Second, func(logger *slog.Logger, count int32) {
			logger.Warn("[PubSubMemberDeliveryActor] Throttled logs", slog.Int("count", int(count)))
		}),
	}
}

// Receive dispatches a batch and collects delivery reports on the actor's mailbox.
func (p *PubSubMemberDeliveryActor) Receive(ctx actor.Context) {
	batch, ok := ctx.Message().(*DeliverBatchRequest)
	if !ok || batch == nil || batch.PubSubBatch == nil || batch.Subscribers == nil {
		return
	}

	topicBatch := &PubSubAutoRespondBatch{Envelopes: batch.PubSubBatch.Envelopes}
	var pending int
	var failures []*SubscriberDeliveryReport

	for _, subscriber := range batch.Subscribers.Subscribers {
		future := p.DeliverBatch(ctx, topicBatch, subscriber)
		if future == nil {
			continue
		}
		pending++
		// Each continuation runs on the mailbox after this receive has
		// dispatched the whole batch. Subsequent batches can dispatch meanwhile.
		ctx.ReenterAfter(future, func(_ any, err error) {
			if err != nil {
				failures = append(failures, p.failedDelivery(ctx, subscriber, err))
			}
			pending--
			if pending == 0 && len(failures) > 0 {
				p.reportFailures(ctx, batch.Topic, failures)
			}
		})
	}
}

func failedDeliveryStatus(err error) DeliveryStatus {
	switch err {
	case actor.ErrTimeout, remote.ErrTimeout:
		return DeliveryStatus_Timeout
	case actor.ErrDeadLetter, remote.ErrDeadLetter:
		return DeliveryStatus_SubscriberNoLongerReachable
	default:
		return DeliveryStatus_OtherError
	}
}

func (p *PubSubMemberDeliveryActor) failedDelivery(ctx actor.Context, subscriber *SubscriberIdentity, err error) *SubscriberDeliveryReport {
	if p.shouldThrottle() == actor.Open {
		if pid := subscriber.GetPid(); pid != nil {
			ctx.Logger().Error("Pub-sub message failed to deliver to PID", slog.String("pid", pid.String()), slog.Any("error", err))
		} else if identity := subscriber.GetClusterIdentity(); identity != nil {
			ctx.Logger().Error("Pub-sub message failed to deliver to cluster identity", slog.String("cluster identity", identity.String()), slog.Any("error", err))
		}
	}

	return &SubscriberDeliveryReport{Status: failedDeliveryStatus(err), Subscriber: subscriber}
}

func (p *PubSubMemberDeliveryActor) reportFailures(ctx actor.Context, topic string, failures []*SubscriberDeliveryReport) {
	cluster := GetCluster(ctx.ActorSystem())
	if cluster != nil && topic != "" && !cluster.ActorSystem.IsStopped() {
		// The topic owns cleanup and its reply need not hold up delivery.
		_, _ = cluster.RequestFuture(topic, TopicActorKind, &NotifyAboutFailingSubscribersRequest{InvalidDeliveries: failures})
	}
}

// DeliverBatch delivers PubSubAutoRespondBatch to SubscriberIdentity.
func (p *PubSubMemberDeliveryActor) DeliverBatch(ctx actor.Context, batch *PubSubAutoRespondBatch, subscriber *SubscriberIdentity) actor.Future {
	if _, valid := subscriberKeyOf(subscriber); !valid || batch == nil {
		return nil
	}
	if pid := subscriber.GetPid(); pid != nil {
		return p.DeliverToPid(ctx, batch, pid)
	}
	if ci := subscriber.GetClusterIdentity(); ci != nil {
		return p.DeliverToClusterIdentity(ctx, batch, ci)
	}
	return nil
}

// DeliverToPid delivers a batch only to a PID on this actor system.
func (p *PubSubMemberDeliveryActor) DeliverToPid(ctx actor.Context, batch *PubSubAutoRespondBatch, pid *actor.PID) actor.Future {
	if batch == nil || pid == nil || pid.Id == "" || pid.Address != ctx.ActorSystem().Address() {
		return nil
	}
	return ctx.RequestFuture(pid, batch, p.subscriberTimeout)
}

// DeliverToClusterIdentity delivers PubSubAutoRespondBatch to ClusterIdentity.
func (p *PubSubMemberDeliveryActor) DeliverToClusterIdentity(ctx actor.Context, batch *PubSubAutoRespondBatch, identity *ClusterIdentity) actor.Future {
	cluster := GetCluster(ctx.ActorSystem())
	if cluster == nil || batch == nil || identity == nil || identity.Identity == "" || identity.Kind == "" {
		return nil
	}
	pid := cluster.Get(identity.Identity, identity.Kind)
	if pid == nil {
		return nil
	}
	return ctx.RequestFuture(pid, batch, p.subscriberTimeout)
}
