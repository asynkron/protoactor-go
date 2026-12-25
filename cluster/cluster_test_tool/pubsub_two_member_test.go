package cluster_test_tool

import (
	"context"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/stretchr/testify/require"
)

func waitDeliveries(t *testing.T, f *PubSubClusterFixture, count int) []Delivery {
	t.Helper()
	var result []Delivery
	require.Eventually(t, func() bool {
		f.DeliveriesLock.RLock()
		defer f.DeliveriesLock.RUnlock()
		result = append([]Delivery(nil), f.Deliveries...)
		return len(result) >= count
	}, 10*time.Second, 20*time.Millisecond)
	return result
}

func TestPubSubTwoMembersBatchOrderAndUnsubscribe(t *testing.T) {
	f := NewPubSubClusterFixture(t, 2, true)
	f.Initialize()
	t.Cleanup(f.ShutDown)
	members := f.GetMembers()
	const topic = "two-member-order"
	pid := members[1].ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if msg, ok := ctx.Message().(*DataPublished); ok {
			f.AppendDelivery(Delivery{Identity: "pid", Data: int(msg.Data)})
		}
	}))
	_, err := members[1].SubscribeByPid(topic, pid, cluster.WithTimeout(5*time.Second))
	require.NoError(t, err)
	identity := cluster.NewClusterIdentity("virtual", PubSubSubscriberKind)
	_, err = members[0].SubscribeByClusterIdentity(topic, identity, cluster.WithTimeout(5*time.Second))
	require.NoError(t, err)
	response, err := f.PublishDataBatch(topic, []int{1, 2, 3})
	require.NoError(t, err)
	require.Equal(t, cluster.PublishStatus_Ok, response.Status)
	deliveries := waitDeliveries(t, f, 6)
	for _, name := range []string{"pid", "virtual"} {
		var values []int
		for _, delivery := range deliveries {
			if delivery.Identity == name {
				values = append(values, delivery.Data)
			}
		}
		require.Equal(t, []int{1, 2, 3}, values, name)
	}
	_, err = members[1].UnsubscribeByPid(topic, pid, cluster.WithTimeout(5*time.Second))
	require.NoError(t, err)
	_, err = members[0].UnsubscribeByClusterIdentity(topic, identity, cluster.WithTimeout(5*time.Second))
	require.NoError(t, err)
	_, err = f.PublishDataBatch(topic, []int{4, 5})
	require.NoError(t, err)
	time.Sleep(500 * time.Millisecond)
	f.DeliveriesLock.RLock()
	defer f.DeliveriesLock.RUnlock()
	require.Len(t, f.Deliveries, 6)
}

func TestPubSubTopicIdleReactivation(t *testing.T) {
	for _, useDefault := range []bool{true, false} {
		name := "configured-store"
		if useDefault {
			name = "default-store"
		}
		t.Run(name, func(t *testing.T) {
			f := NewPubSubClusterFixture(t, 2, useDefault)
			const topic = "idle-reactivation"
			if !useDefault {
				require.NoError(t, f.subscriberStore.Set(context.Background(), topic, &cluster.Subscribers{}))
			}
			f.Initialize()
			t.Cleanup(f.ShutDown)
			member := f.GetMembers()[0]
			identity := cluster.NewClusterIdentity("idle-virtual", PubSubSubscriberKind)
			_, err := member.SubscribeByClusterIdentity(topic, identity, cluster.WithTimeout(5*time.Second))
			require.NoError(t, err)
			_, err = member.Publisher().Initialize(context.Background(), topic, cluster.PublisherConfig{IdleTimeout: time.Second})
			require.NoError(t, err)
			old := member.Get(topic, cluster.TopicActorKind)
			require.NotNil(t, old)
			time.Sleep(2 * time.Second)
			var next *actor.PID
			require.Eventually(t, func() bool {
				next = member.Get(topic, cluster.TopicActorKind)
				return next != nil && next.String() != old.String()
			}, 10*time.Second, 100*time.Millisecond)
			_, err = f.PublishData(topic, 7)
			require.NoError(t, err)
			if useDefault {
				// The default EmptyKeyValueStore does not persist subscriptions.
				time.Sleep(500 * time.Millisecond)
				f.DeliveriesLock.RLock()
				count := len(f.Deliveries)
				f.DeliveriesLock.RUnlock()
				require.Zero(t, count)
				_, err = member.SubscribeByClusterIdentity(topic, identity, cluster.WithTimeout(5*time.Second))
				require.NoError(t, err)
				_, err = f.PublishData(topic, 7)
				require.NoError(t, err)
			}
			require.Equal(t, []Delivery{{Identity: "idle-virtual", Data: 7}}, waitDeliveries(t, f, 1))
		})
	}
}

func TestPubSubRemovesDepartedMemberPID(t *testing.T) {
	f := NewPubSubClusterFixture(t, 2, false)
	const topic = "departed-pid"
	require.NoError(t, f.subscriberStore.Set(context.Background(), topic, &cluster.Subscribers{}))
	f.Initialize()
	t.Cleanup(f.ShutDown)
	members := f.GetMembers()
	topicPID := members[0].Get(topic, cluster.TopicActorKind)
	require.NotNil(t, topicPID)
	staying, leaving := members[0], members[1]
	if topicPID.Address == leaving.ActorSystem.Address() {
		staying, leaving = leaving, staying
	}
	props := actor.PropsFromFunc(func(actor.Context) {})
	stayingPID := staying.ActorSystem.Root.Spawn(props)
	leavingPID := leaving.ActorSystem.Root.Spawn(props)
	_, err := leaving.SubscribeByPid(topic, leavingPID, cluster.WithTimeout(5*time.Second))
	require.NoError(t, err)
	_, err = staying.SubscribeByPid(topic, stayingPID, cluster.WithTimeout(5*time.Second))
	require.NoError(t, err)
	f.RemoveNode(leaving, true)
	require.Eventually(t, func() bool {
		subscribers, getErr := f.GetSubscribersForTopic(topic)
		if getErr != nil || len(subscribers.Subscribers) != 1 {
			return false
		}
		pid := subscribers.Subscribers[0].GetPid()
		return pid != nil && pid.Address == stayingPID.Address && pid.Id == stayingPID.Id
	}, 15*time.Second, 50*time.Millisecond)
}
