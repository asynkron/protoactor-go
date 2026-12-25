package etcd

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/asynkron/protoactor-go/cluster"
	"github.com/stretchr/testify/require"
	"go.etcd.io/etcd/api/v3/etcdserverpb"
	"go.etcd.io/etcd/api/v3/mvccpb"
	"go.etcd.io/etcd/api/v3/v3rpc/rpctypes"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// Literal etcd snapshots and journal events drive the real provider synchronously.
// Only etcd's key range and inclusive watch revision semantics are modeled here;
// membership reconciliation and topology publication belong to production code.
type discoveryStore struct {
	clientv3.KV
	snapshots []*clientv3.GetResponse
	err       error
}

func (s *discoveryStore) Get(_ context.Context, key string, opts ...clientv3.OpOption) (*clientv3.GetResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	snapshot := s.snapshots[0]
	if len(s.snapshots) > 1 {
		s.snapshots = s.snapshots[1:]
	}
	op := clientv3.OpGet(key, opts...)
	response := &clientv3.GetResponse{Header: snapshot.Header}
	for _, kv := range snapshot.Kvs {
		if discoveryKeyInRange(kv.Key, op) {
			response.Kvs = append(response.Kvs, kv)
		}
	}
	return response, nil
}

type discoveryWatcher struct {
	clientv3.Watcher
	events    []*clientv3.Event
	compacted bool
}

func (w *discoveryWatcher) Watch(_ context.Context, key string, opts ...clientv3.OpOption) clientv3.WatchChan {
	op := clientv3.OpGet(key, opts...)
	response := clientv3.WatchResponse{Header: etcdserverpb.ResponseHeader{Revision: 15}}
	for _, event := range w.events {
		// These events predate Watch creation; an unversioned watch cannot replay them.
		if op.Rev() > 0 && event.Kv.ModRevision >= op.Rev() && discoveryKeyInRange(event.Kv.Key, op) {
			response.Events = append(response.Events, event)
		}
	}
	stream := make(chan clientv3.WatchResponse, 2)
	stream <- response
	if w.compacted {
		stream <- clientv3.WatchResponse{Canceled: true, CompactRevision: 20}
	}
	close(stream)
	return stream
}

func discoveryKeyInRange(key []byte, op clientv3.Op) bool {
	if len(op.RangeBytes()) == 0 {
		return bytes.Equal(key, op.KeyBytes())
	}
	return bytes.Compare(key, op.KeyBytes()) >= 0 && bytes.Compare(key, op.RangeBytes()) < 0
}

func discoveryKV(t *testing.T, key string, node *Node, revision int64) *mvccpb.KeyValue {
	t.Helper()
	value, err := node.Serialize()
	require.NoError(t, err)
	return &mvccpb.KeyValue{Key: []byte(key), Value: value, Lease: 1, ModRevision: revision}
}

func TestDiscoveryResyncAfterWatchLoss(t *testing.T) {
	for _, memberMode := range []bool{false, true} {
		for _, compacted := range []bool{false, true} {
			name := "client"
			if memberMode {
				name = "member"
			}
			if compacted {
				name += "/compacted"
			} else {
				name += "/closed"
			}
			t.Run(name, func(t *testing.T) {
				registration := &lifecycleStore{values: map[string]string{}}
				client := &clientv3.Client{KV: registration, Lease: &lifecycleLease{}}
				provider, err := NewWithConfig("/discovery", clientv3.Config{}, WithEtcdClient(client))
				require.NoError(t, err)
				c := newClusterForTest("orders", "127.0.0.1:8000", provider)
				t.Cleanup(c.ActorSystem.Shutdown)
				require.NoError(t, provider.init(c))
				if memberMode {
					require.NoError(t, provider.registerService())
					provider.startRoleChangedNotifyLoop()
				}
				// No discovery or keepalive workers run here; restore the registration store
				// before the provider deregisters its owned key during cleanup.
				t.Cleanup(func() {
					client.KV = registration
					require.NoError(t, provider.Shutdown(true))
				})

				old := NewNode("old-incarnation", "127.0.0.1", 8001, []string{"old-kind"})
				fresh := NewNode("fresh-incarnation", old.Host, old.Port, []string{"new-kind"})
				gap := NewNode("joined-in-gap", "127.0.0.1", 8002, []string{"echo"})
				transient := NewNode("short-lived", "127.0.0.1", 8003, nil)
				sibling := NewNode("another-cluster", "127.0.0.1", 8004, nil)
				key := func(node *Node) string { return provider.buildKey(provider.clusterName, node.ID) }
				provider.updateNodes([]*Node{old})
				if memberMode {
					provider.updateNodesWithSelf([]*Node{old})
				}

				var published *cluster.ClusterTopology
				subscription := c.ActorSystem.EventStream.Subscribe(func(event any) {
					if topology, ok := event.(*cluster.ClusterTopology); ok {
						published = topology
					}
				})
				defer c.ActorSystem.EventStream.Unsubscribe(subscription)
				provider.publishClusterTopologyEvent()
				assertMembers := func(peers ...*Node) {
					t.Helper()
					want := make([]string, 0, len(peers)+1)
					for _, peer := range peers {
						want = append(want, peer.ID)
					}
					if memberMode {
						want = append(want, provider.self.ID)
					}
					ids := func(members []*cluster.Member) []string {
						result := make([]string, 0, len(members))
						for _, member := range members {
							result = append(result, member.Id)
						}
						return result
					}
					require.NotNil(t, published)
					require.ElementsMatch(t, want, ids(published.Members))
					require.ElementsMatch(t, want, ids(c.MemberList.Members().Members()))
					require.False(t, c.GetBlockedMembers().Contains(provider.self.ID))
				}

				freshKV := discoveryKV(t, key(fresh), fresh, 10)
				gapKV := discoveryKV(t, key(gap), gap, 11)
				siblingKV := discoveryKV(t, provider.buildKey("orders-backup", sibling.ID), sibling, 11)
				oldKV := discoveryKV(t, key(old), old, 14)
				client.KV = &discoveryStore{snapshots: []*clientv3.GetResponse{
					{Header: &etcdserverpb.ResponseHeader{Revision: 10}, Kvs: []*mvccpb.KeyValue{
						freshKV, discoveryKV(t, provider.buildKey("orders-backup", sibling.ID), sibling, 10),
					}},
					// Leadership reads see a later revision than the membership snapshot.
					{Header: &etcdserverpb.ResponseHeader{Revision: 15}, Kvs: []*mvccpb.KeyValue{freshKV, gapKV, siblingKV, oldKV}},
				}}
				client.Watcher = &discoveryWatcher{compacted: compacted, events: []*clientv3.Event{
					{Type: clientv3.EventTypePut, Kv: gapKV},
					{Type: clientv3.EventTypePut, Kv: siblingKV},
					{Type: clientv3.EventTypePut, Kv: discoveryKV(t, key(transient), transient, 12)},
					{Type: clientv3.EventTypeDelete, Kv: &mvccpb.KeyValue{Key: []byte(key(transient)), ModRevision: 13}},
					// Delayed discovery must not revive an identity already removed by the snapshot.
					{Type: clientv3.EventTypePut, Kv: oldKV},
				}}
				err = provider.keepWatching(context.Background())
				if compacted {
					require.ErrorIs(t, err, rpctypes.ErrCompacted)
				} else {
					require.NoError(t, err)
				}
				assertMembers(fresh, gap)
				require.True(t, c.GetBlockedMembers().Contains(old.ID))
				require.Equal(t, []string{"new-kind"}, c.MemberList.Members().GetMemberById(fresh.ID).Kinds)

				// A deletion missed during watch loss is recovered from the next list.
				client.KV = &discoveryStore{snapshots: []*clientv3.GetResponse{
					{Header: &etcdserverpb.ResponseHeader{Revision: 20}, Kvs: []*mvccpb.KeyValue{freshKV}},
				}}
				client.Watcher = &discoveryWatcher{}
				require.NoError(t, provider.keepWatching(context.Background()))
				assertMembers(fresh)
				require.True(t, c.GetBlockedMembers().Contains(gap.ID))

				// Empty authoritative snapshots must also purge the last remote member.
				client.KV = &discoveryStore{snapshots: []*clientv3.GetResponse{{Header: &etcdserverpb.ResponseHeader{Revision: 30}}}}
				require.NoError(t, provider.keepWatching(context.Background()))
				assertMembers()
			})
		}
	}
}

func TestDiscoveryFailedSnapshotPreservesMembership(t *testing.T) {
	fetchErr := errors.New("snapshot unavailable")
	client := &clientv3.Client{KV: &discoveryStore{err: fetchErr}}
	provider, err := NewWithConfig("/discovery", clientv3.Config{}, WithEtcdClient(client))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, provider.Shutdown(true)) })
	c := newClusterForTest("orders", "127.0.0.1:8000", provider)
	t.Cleanup(c.ActorSystem.Shutdown)
	require.NoError(t, provider.init(c))
	peer := NewNode("peer", "127.0.0.1", 8001, nil)
	provider.updateNodes([]*Node{peer})
	provider.publishClusterTopologyEvent()
	require.ErrorIs(t, provider.keepWatching(context.Background()), fetchErr)
	require.True(t, c.MemberList.ContainsMemberID(peer.ID), "a failed list must not publish a departure")
}
