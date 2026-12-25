package etcd

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

func newIntegrationProvider() (*Provider, error) {
	endpoint := os.Getenv("PROTOACTOR_TEST_ETCD_ADDR")
	if endpoint == "" {
		return New()
	}
	return NewWithConfig("/protoactor", clientv3.Config{
		Endpoints: []string{endpoint}, DialTimeout: 5 * time.Second,
	})
}

func newClusterForTest(name string, addr string, cp cluster.ClusterProvider) *cluster.Cluster {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		panic(err)
	}
	port, _ := strconv.Atoi(portText)
	remoteConfig := remote.Configure(host, port, remote.WithAuthentication("test-only-cluster-secret-000000000000"))
	config := cluster.Configure(name, cp, nil, remoteConfig)

	system := actor.NewActorSystem()
	c := cluster.New(system, config)
	// use for test without start remote
	c.ActorSystem.ProcessRegistry.Address = addr
	c.MemberList = cluster.NewMemberList(c)

	return c
}

func TestStartMember(t *testing.T) {
	if testing.Short() {
		return
	}

	a := assert.New(t)

	p, err := newIntegrationProvider()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Shutdown(true) }()

	c := newClusterForTest("test_etcd_provider", "127.0.0.1:8000", p)
	eventstream := c.ActorSystem.EventStream
	ch := make(chan interface{}, 16)

	eventstream.Subscribe(func(m interface{}) {
		if _, ok := m.(*cluster.ClusterTopology); ok {
			ch <- m
		}
	})

	err = p.StartMember(c)
	require.NoError(t, err)

	select {
	case <-time.After(5 * time.Second):
		a.FailNow("no member joined yet")

	case m := <-ch:
		// member joined
		msg, _ := m.(*cluster.ClusterTopology)

		members := []*cluster.Member{
			{
				// Id:    "test_etcd_provider@127.0.0.1:8000",
				Id:    fmt.Sprintf("test_etcd_provider@%s", c.ActorSystem.ID),
				Host:  "127.0.0.1",
				Port:  8000,
				Kinds: []string{},
			},
		}

		a.Equal(members, msg.Members)
		a.Equal(members, msg.Joined)
		a.Empty(msg.Left)

	}
}

func TestStartMember_Multiple(t *testing.T) {
	if testing.Short() {
		return
	}

	a := assert.New(t)
	members := []struct {
		cluster string
		host    string
		port    int
	}{
		{"mycluster2", "127.0.0.1", 8001},
		{"mycluster2", "127.0.0.1", 8002},
		{"mycluster2", "127.0.0.1", 8003},
	}

	p := make([]*Provider, len(members))

	var err error

	t.Cleanup(func() {
		for i := range p {
			if p[i] != nil {
				_ = p[i].Shutdown(true)
			}
		}
	})

	for i, member := range members {
		addr := fmt.Sprintf("%s:%d", member.host, member.port)
		p[i], err = newIntegrationProvider()
		if err != nil {
			t.Fatal(err)
		}

		c := newClusterForTest(member.cluster, addr, p[i])
		err := p[i].StartMember(c)
		a.NoError(err)
	}

	wantAddresses := make([]string, len(members))
	for i, member := range members {
		wantAddresses[i] = net.JoinHostPort(member.host, strconv.Itoa(member.port))
	}

	for i := range p {
		nodes, err := p[i].fetchNodes()
		a.NoError(err)
		addresses := make([]string, len(nodes))
		for i, node := range nodes {
			addresses[i] = net.JoinHostPort(node.Host, strconv.Itoa(node.Port))
		}
		a.ElementsMatch(wantAddresses, addresses)
	}
}

func TestWatchLeaseRecoveryPreservesLocalMembership(t *testing.T) {
	for _, memberMode := range []bool{true, false} {
		name := "client"
		if memberMode {
			name = "member"
		}
		t.Run(name, func(t *testing.T) {
			store := &lifecycleStore{values: map[string]string{}}
			client := &clientv3.Client{KV: store, Lease: &lifecycleLease{}}
			provider, err := NewWithConfig("/recovery", clientv3.Config{}, WithEtcdClient(client))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, provider.Shutdown(true)) })
			c := newClusterForTest("recovery", "127.0.0.1:8000", provider)
			t.Cleanup(c.ActorSystem.Shutdown)
			require.NoError(t, provider.init(c))
			peer := NewNode("peer", "127.0.0.1", 8001, nil)
			nextPeer := NewNode("next-peer", "127.0.0.1", 8002, nil)
			if memberMode {
				require.NoError(t, provider.registerService())
				provider.updateNodesWithSelf([]*Node{peer})
			} else {
				provider.updateNodes([]*Node{peer})
			}

			var publishedMembers []*cluster.Member
			subscription := c.ActorSystem.EventStream.Subscribe(func(event interface{}) {
				if topology, ok := event.(*cluster.ClusterTopology); ok {
					publishedMembers = topology.Members
				}
			})
			t.Cleanup(func() { c.ActorSystem.EventStream.Unsubscribe(subscription) })
			provider.publishClusterTopologyEvent()

			assertMembership := func(want ...*Node) {
				t.Helper()
				wantIDs := make([]string, 0, len(want))
				for _, node := range want {
					wantIDs = append(wantIDs, node.ID)
				}
				memberIDs := func(members []*cluster.Member) []string {
					ids := make([]string, 0, len(members))
					for _, member := range members {
						ids = append(ids, member.Id)
					}
					return ids
				}
				require.ElementsMatch(t, wantIDs, memberIDs(provider.createClusterTopologyEvent()))
				require.ElementsMatch(t, wantIDs, memberIDs(publishedMembers))
				require.ElementsMatch(t, wantIDs, memberIDs(c.MemberList.Members().Members()))
				require.False(t, c.GetBlockedMembers().Contains(provider.self.ID), "own lease events must not block self")
			}
			want := []*Node{peer}
			if memberMode {
				want = append(want, provider.self)
			}
			assertMembership(want...)

			watchEvent := func(eventType mvccpb.Event_EventType, node *Node, lease int64) *clientv3.Event {
				t.Helper()
				value, err := node.Serialize()
				require.NoError(t, err)
				return &clientv3.Event{Type: eventType, Kv: &mvccpb.KeyValue{
					Key: []byte(provider.buildKey(provider.clusterName, node.ID)), Value: value, Lease: lease,
				}}
			}
			consume := func(events ...*clientv3.Event) {
				t.Helper()
				// A closed finite stream drives the production watch consumer synchronously.
				stream := make(chan clientv3.WatchResponse, 1)
				stream <- clientv3.WatchResponse{Events: events}
				close(stream)
				require.NoError(t, provider.consumeWatch(context.Background(), stream))
			}

			consume(watchEvent(clientv3.EventTypeDelete, provider.self, 1))
			assertMembership(want...)
			consume(watchEvent(clientv3.EventTypePut, provider.self, 2))
			assertMembership(want...)

			// A new peer forces MemberList past its unchanged-topology shortcut.
			// Include an update for the original peer in the same watch response.
			peer = NewNode(peer.ID, peer.Host, 8011, []string{"echo"})
			consume(watchEvent(clientv3.EventTypePut, peer, 3), watchEvent(clientv3.EventTypePut, nextPeer, 4))
			want = append(want, nextPeer)
			assertMembership(want...)
			require.EqualValues(t, peer.Port, c.MemberList.Members().GetMemberById(peer.ID).Port)
			require.Equal(t, peer.Kinds, c.MemberList.Members().GetMemberById(peer.ID).Kinds)

			consume(watchEvent(clientv3.EventTypeDelete, peer, 3))
			want = []*Node{nextPeer}
			if memberMode {
				want = append(want, provider.self)
			}
			assertMembership(want...)
			require.True(t, c.GetBlockedMembers().Contains(peer.ID), "genuine departures retain blocking policy")
		})
	}
}
