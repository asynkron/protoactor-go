package cluster

import (
	"fmt"

	"github.com/asynkron/protoactor-go/actor"
)

// pubSubResponse preserves a topic's explicit rejection and handles
// unexpected replies without panicking in the caller.
func pubSubResponse[T any](response any, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	if failure, ok := response.(*GrainErrorResponse); ok && failure != nil {
		return nil, failure
	}
	result, ok := response.(*T)
	if !ok || result == nil {
		return nil, fmt.Errorf("pubsub: unexpected response %T", response)
	}
	return result, nil
}

// Publisher creates a publisher that sends messages directly to the topic actor.
func (c *Cluster) Publisher() Publisher {
	return NewPublisher(c)
}

// BatchingProducer creates a batching producer for the supplied topic.
func (c *Cluster) BatchingProducer(topic string, opts ...BatchingProducerConfigOption) *BatchingProducer {
	return NewBatchingProducer(c.Publisher(), topic, opts...)
}

// SubscribeByPid subscribes to a PubSub topic by subscriber PID.
func (c *Cluster) SubscribeByPid(topic string, pid *actor.PID, opts ...GrainCallOption) (*SubscribeResponse, error) {
	res, err := c.Request(topic, TopicActorKind, &SubscribeRequest{
		Subscriber: &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: pid}},
	}, opts...)
	return pubSubResponse[SubscribeResponse](res, err)
}

// SubscribeByClusterIdentity subscribes to a PubSub topic by cluster identity.
func (c *Cluster) SubscribeByClusterIdentity(topic string, identity *ClusterIdentity, opts ...GrainCallOption) (*SubscribeResponse, error) {
	res, err := c.Request(topic, TopicActorKind, &SubscribeRequest{
		Subscriber: &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: identity}},
	}, opts...)
	return pubSubResponse[SubscribeResponse](res, err)
}

// SubscribeWithReceive spawns an actor to receive publications for the topic.
func (c *Cluster) SubscribeWithReceive(topic string, receive actor.ReceiveFunc, opts ...GrainCallOption) (*SubscribeResponse, error) {
	_, response, err := c.SubscribeWithReceivePID(topic, receive, opts...)
	return response, err
}

// SubscribeWithReceivePID spawns and subscribes an actor to the topic.
// Callers can unsubscribe and stop the actor using the returned PID.
// A failed subscription stops the spawned actor and returns a nil PID.
func (c *Cluster) SubscribeWithReceivePID(topic string, receive actor.ReceiveFunc, opts ...GrainCallOption) (*actor.PID, *SubscribeResponse, error) {
	root := c.ActorSystem.Root
	pid := root.Spawn(actor.PropsFromFunc(receive))
	response, err := c.SubscribeByPid(topic, pid, opts...)
	if err != nil {
		root.Stop(pid)
		return nil, response, err
	}
	return pid, response, nil
}

// UnsubscribeByPid unsubscribes from a PubSub topic by subscriber PID.
func (c *Cluster) UnsubscribeByPid(topic string, pid *actor.PID, opts ...GrainCallOption) (*UnsubscribeResponse, error) {
	res, err := c.Request(topic, TopicActorKind, &UnsubscribeRequest{
		Subscriber: &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: pid}},
	}, opts...)
	return pubSubResponse[UnsubscribeResponse](res, err)
}

// UnsubscribeByClusterIdentity unsubscribes from a PubSub topic by cluster identity.
func (c *Cluster) UnsubscribeByClusterIdentity(topic string, identity *ClusterIdentity, opts ...GrainCallOption) (*UnsubscribeResponse, error) {
	res, err := c.Request(topic, TopicActorKind, &UnsubscribeRequest{
		Subscriber: &SubscriberIdentity{Identity: &SubscriberIdentity_ClusterIdentity{ClusterIdentity: identity}},
	}, opts...)
	return pubSubResponse[UnsubscribeResponse](res, err)
}

// UnsubscribeByIdentityAndKind unsubscribes from a PubSub topic by cluster identity.
func (c *Cluster) UnsubscribeByIdentityAndKind(topic string, identity string, kind string, opts ...GrainCallOption) (*UnsubscribeResponse, error) {
	return c.UnsubscribeByClusterIdentity(topic, NewClusterIdentity(identity, kind), opts...)
}
