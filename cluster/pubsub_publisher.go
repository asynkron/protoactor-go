package cluster

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

// PublisherConfig configures topic initialization for a publisher.
type PublisherConfig struct {
	IdleTimeout time.Duration
}

// Publisher initializes topics and publishes protobuf messages or batches.
type Publisher interface {
	// Initialize prepares the topic for publication.
	Initialize(ctx context.Context, topic string, config PublisherConfig) (*Acknowledge, error)

	// PublishBatch publishes a batch of messages to the topic. A successful
	// response acknowledges dispatch by the topic. Subscriber delivery is asynchronous.
	PublishBatch(ctx context.Context, topic string, batch *PubSubBatch, opts ...GrainCallOption) (*PublishResponse, error)

	// Publish publishes a single message with the same acknowledgement as PublishBatch.
	Publish(ctx context.Context, topic string, message proto.Message, opts ...GrainCallOption) (*PublishResponse, error)

	// Logger returns the publisher's logger.
	Logger() *slog.Logger
}

type defaultPublisher struct {
	cluster *Cluster
}

// NewPublisher creates a publisher backed by cluster requests to topic actors.
func NewPublisher(cluster *Cluster) Publisher {
	return &defaultPublisher{
		cluster: cluster,
	}
}

func (p *defaultPublisher) Logger() *slog.Logger {
	return p.cluster.Logger()
}

func (p *defaultPublisher) Initialize(ctx context.Context, topic string, config PublisherConfig) (*Acknowledge, error) {
	res, err := p.cluster.RequestWithContext(ctx, topic, TopicActorKind, &Initialize{
		IdleTimeout: durationpb.New(config.IdleTimeout),
	})
	return pubSubResponse[Acknowledge](res, err)
}

func (p *defaultPublisher) PublishBatch(ctx context.Context, topic string, batch *PubSubBatch, opts ...GrainCallOption) (*PublishResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if batch == nil {
		return nil, NewGrainErrorResponse(ErrorReason_INVALID_ARGUMENT, "missing pubsub batch")
	}
	for _, message := range batch.Envelopes {
		if message == nil || !message.ProtoReflect().IsValid() {
			return nil, NewGrainErrorResponse(ErrorReason_INVALID_ARGUMENT, "missing pubsub message")
		}
	}
	res, err := p.cluster.RequestWithContext(ctx, topic, TopicActorKind, batch, opts...)
	reply, err := pubSubResponse[PublishResponse](res, err)
	if err == nil && reply.Status == PublishStatus_Failed {
		// BatchingProducer uses the error to retry or fail its receipts.
		return reply, NewGrainErrorResponse(ErrorReason_UNAVAILABLE, "topic failed to publish batch")
	}
	return reply, err
}

func (p *defaultPublisher) Publish(ctx context.Context, topic string, message proto.Message, opts ...GrainCallOption) (*PublishResponse, error) {
	return p.PublishBatch(ctx, topic, &PubSubBatch{
		Envelopes: []proto.Message{message},
	}, opts...)
}
