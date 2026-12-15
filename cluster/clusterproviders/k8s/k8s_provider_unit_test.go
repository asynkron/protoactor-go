package k8s

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/identitylookup/disthash"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func newTestPod(name, namespace, uid, ip string, createdAt time.Time, labels map[string]string) *v1.Pod {
	return &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         namespace,
			UID:               types.UID(uid),
			CreationTimestamp: metav1.NewTime(createdAt),
			Labels:            labels,
		},
		Status: v1.PodStatus{
			Phase: v1.PodRunning,
			PodIP: ip,
			PodIPs: []v1.PodIP{
				{IP: ip},
			},
			ContainerStatuses: []v1.ContainerStatus{
				{Name: "app", Ready: true},
			},
		},
	}
}

func newClusterWithKinds(name, addr string, cp cluster.ClusterProvider, kinds ...*cluster.Kind) *cluster.Cluster {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		panic(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		panic(err)
	}
	remoteConfig := remote.Configure(host, port)
	config := cluster.Configure(name, cp, disthash.New(), remoteConfig, cluster.WithKinds(kinds...))

	system := actor.NewActorSystem()
	c := cluster.New(system, config)
	c.ActorSystem.ProcessRegistry.Address = addr
	c.MemberList = cluster.NewMemberList(c)
	c.Remote = remote.NewRemote(system, config.RemoteConfig)
	return c
}

func TestNewWithClient_RejectsNilClient(t *testing.T) {
	p, err := NewWithClient(nil)
	assert.Nil(t, p)
	assert.Error(t, err)
}

func TestInit_FailsClosedWithoutNamespace(t *testing.T) {
	t.Setenv("POD_NAMESPACE", "")

	client := fake.NewSimpleClientset()
	p, err := NewWithClient(client, WithPodName("pod-1"))
	require.NoError(t, err)
	p.namespaceFile = filepath.Join(t.TempDir(), "does-not-exist")

	c := newClusterForTest("my-cluster", "127.0.0.1:8080", p, disthash.New())
	err = p.StartMember(c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "namespace")

	err = p.StartClient(c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "namespace")
}

func TestInit_ReadsAndTrimsNamespaceFile(t *testing.T) {
	t.Setenv("POD_NAMESPACE", "")

	nsFile := filepath.Join(t.TempDir(), "namespace")
	require.NoError(t, os.WriteFile(nsFile, []byte("  prod-actors\n"), 0o600))

	client := fake.NewSimpleClientset()
	p, err := NewWithClient(client, WithPodName("pod-1"))
	require.NoError(t, err)
	p.namespaceFile = nsFile

	c := newClusterForTest("my-cluster", "127.0.0.1:8080", p, disthash.New())
	require.NoError(t, p.init(c, true))
	assert.Equal(t, "prod-actors", p.namespace)
	assert.Equal(t, c.ActorSystem.ID, p.id)
}

func TestInit_ValidatesClusterNameKindsAndPort(t *testing.T) {
	client := fake.NewSimpleClientset()

	t.Run("invalid cluster name with selector injection chars", func(t *testing.T) {
		p, err := NewWithClient(client, WithNamespace("default"), WithPodName("pod-1"))
		require.NoError(t, err)
		c := newClusterForTest("my-cluster,other=foo", "127.0.0.1:8080", p, disthash.New())
		err = p.StartMember(c)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid cluster name")
	})

	t.Run("invalid cluster kind label key", func(t *testing.T) {
		p, err := NewWithClient(client, WithNamespace("default"), WithPodName("pod-1"))
		require.NoError(t, err)
		badKind := cluster.NewKind("bad kind/with spaces", actor.PropsFromFunc(func(actor.Context) {}))
		c := newClusterWithKinds("my-cluster", "127.0.0.1:8080", p, badKind)
		err = p.StartMember(c)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid cluster kind")
	})

	t.Run("invalid member port", func(t *testing.T) {
		p, err := NewWithClient(client, WithNamespace("default"), WithPodName("pod-1"))
		require.NoError(t, err)
		remoteConfig := remote.Configure("127.0.0.1", 0)
		config := cluster.Configure("my-cluster", p, disthash.New(), remoteConfig)
		system := actor.NewActorSystem()
		c := cluster.New(system, config)
		c.ActorSystem.ProcessRegistry.Address = "nonhost"
		c.MemberList = cluster.NewMemberList(c)

		err = p.StartMember(c)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid member port")
	})
}

func TestRegisterAndDeregisterMember_MergePatchAndPrecedence(t *testing.T) {
	now := time.Now()

	t.Run("overwrites stale cluster labels and preserves unrelated labels", func(t *testing.T) {
		existingPod := newTestPod("pod-1", "actors-ns", "uid-1", "10.0.0.1", now, map[string]string{
			"app":                       "orders-service",
			"network-policy":            "restricted",
			LabelCluster:                "stale-cluster",
			LabelPort:                   "9999",
			LabelMemberID:               "old-blocked-member-id",
			LabelKind + "-staleKind":    "true",
			LabelPrefix + "custom-old":  "old",
		})

		client := fake.NewSimpleClientset(existingPod)
		p, err := NewWithClient(client, WithNamespace("actors-ns"), WithPodName("pod-1"))
		require.NoError(t, err)

		ordersKind := cluster.NewKind("orders", actor.PropsFromFunc(func(actor.Context) {}))
		c := newClusterWithKinds("prod-cluster", "10.0.0.1:8080", p, ordersKind)
		require.NoError(t, p.init(c, true))

		require.NoError(t, p.registerMember(5*time.Second))

		updated, err := client.CoreV1().Pods("actors-ns").Get(context.Background(), "pod-1", metav1.GetOptions{})
		require.NoError(t, err)

		// Fresh cluster labels must take precedence over stale labels.
		assert.Equal(t, "prod-cluster", updated.Labels[LabelCluster])
		assert.Equal(t, "8080", updated.Labels[LabelPort])
		assert.Equal(t, c.ActorSystem.ID, updated.Labels[LabelMemberID])
		assert.Equal(t, "true", updated.Labels[LabelKind+"-orders"])
		// Stale cluster.proto.actor/* labels must be removed.
		assert.NotContains(t, updated.Labels, LabelKind+"-staleKind")
		assert.NotContains(t, updated.Labels, LabelPrefix+"custom-old")
		// Unrelated labels must be preserved untouched.
		assert.Equal(t, "orders-service", updated.Labels["app"])
		assert.Equal(t, "restricted", updated.Labels["network-policy"])

		// Deregister must remove only cluster.proto.actor/* labels.
		require.NoError(t, p.deregisterMember(5*time.Second))
		deregistered, err := client.CoreV1().Pods("actors-ns").Get(context.Background(), "pod-1", metav1.GetOptions{})
		require.NoError(t, err)
		assert.NotContains(t, deregistered.Labels, LabelCluster)
		assert.NotContains(t, deregistered.Labels, LabelPort)
		assert.NotContains(t, deregistered.Labels, LabelMemberID)
		assert.NotContains(t, deregistered.Labels, LabelKind+"-orders")
		assert.Equal(t, "orders-service", deregistered.Labels["app"])
		assert.Equal(t, "restricted", deregistered.Labels["network-policy"])
	})

	t.Run("works when pod initially has nil metadata labels", func(t *testing.T) {
		unlabeledPod := newTestPod("pod-unlabeled", "actors-ns", "uid-2", "10.0.0.2", now, nil)

		client := fake.NewSimpleClientset(unlabeledPod)
		p, err := NewWithClient(client, WithNamespace("actors-ns"), WithPodName("pod-unlabeled"))
		require.NoError(t, err)

		c := newClusterForTest("prod-cluster", "10.0.0.2:8080", p, disthash.New())
		require.NoError(t, p.init(c, true))

		require.NoError(t, p.registerMember(5*time.Second))

		updated, err := client.CoreV1().Pods("actors-ns").Get(context.Background(), "pod-unlabeled", metav1.GetOptions{})
		require.NoError(t, err)
		assert.Equal(t, "prod-cluster", updated.Labels[LabelCluster])
		assert.Equal(t, c.ActorSystem.ID, updated.Labels[LabelMemberID])
	})
}

func TestStartClient_ShutdownDoesNotDeregisterPod(t *testing.T) {
	now := time.Now()
	memberPod := newTestPod("shared-pod", "actors-ns", "uid-1", "10.0.0.1", now, map[string]string{
		LabelCluster:  "prod-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-1",
	})

	client := fake.NewSimpleClientset(memberPod)
	var patchCalled atomic.Bool
	client.PrependReactor("patch", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		patchCalled.Store(true)
		return false, nil, nil
	})

	fakeWatch := watch.NewFake()
	client.PrependWatchReactor("pods", k8stesting.DefaultWatchReactor(fakeWatch, nil))

	p, err := NewWithClient(client, WithNamespace("actors-ns"), WithPodName("shared-pod"))
	require.NoError(t, err)

	c := newClusterForTest("prod-cluster", "10.0.0.1:8081", p, disthash.New())
	require.NoError(t, p.StartClient(c))
	require.NoError(t, p.Shutdown(true))

	assert.False(t, patchCalled.Load(), "StartClient shutdown must not patch/deregister pod labels")

	podAfter, err := client.CoreV1().Pods("actors-ns").Get(context.Background(), "shared-pod", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, "member-1", podAfter.Labels[LabelMemberID])
}

func TestShutdown_BeforeInitDoesNotPanicAndPreventsStart(t *testing.T) {
	client := fake.NewSimpleClientset()
	p, err := NewWithClient(client, WithNamespace("default"), WithPodName("pod-1"))
	require.NoError(t, err)

	require.NoError(t, p.Shutdown(true))
	// Idempotent second shutdown.
	require.NoError(t, p.Shutdown(true))

	c := newClusterForTest("prod-cluster", "10.0.0.1:8080", p, disthash.New())
	assert.ErrorIs(t, p.StartMember(c), ErrProviderShuttingDown)
	assert.ErrorIs(t, p.StartClient(c), ErrProviderShuttingDown)
}

func TestMapPodsToMembers_ValidationAndDuplicateMemberID(t *testing.T) {
	t0 := time.Now().Add(-5 * time.Minute)
	t1 := time.Now().Add(-1 * time.Minute)
	delTime := metav1.NewTime(time.Now())

	validPod := newTestPod("pod-valid", "ns", "uid-valid", "10.0.0.1", t0, map[string]string{
		LabelCluster:       "my-cluster",
		LabelPort:          "8080",
		LabelMemberID:      "member-1",
		LabelKind + "-a":   "true",
		LabelKind + "-b":   "true",
		LabelKind:          "true", // missing '-' suffix: must be ignored
		LabelKind + "junk": "true", // missing '-' suffix: must be ignored
	})

	duplicatePod := newTestPod("pod-spoof", "ns", "uid-spoof", "10.0.0.99", t1, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-1", // collides with earlier-created validPod
	})

	terminatingPod := newTestPod("pod-terminating", "ns", "uid-term", "10.0.0.2", t0, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-term",
	})
	terminatingPod.DeletionTimestamp = &delTime

	noContainersPod := newTestPod("pod-no-containers", "ns", "uid-nocont", "10.0.0.3", t0, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-nocont",
	})
	noContainersPod.Status.ContainerStatuses = nil

	emptyIDPod := newTestPod("pod-empty-id", "ns", "uid-emptyid", "10.0.0.4", t0, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "8080",
		LabelMemberID: "",
	})

	badPortPod := newTestPod("pod-bad-port", "ns", "uid-badport", "10.0.0.5", t0, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "70000",
		LabelMemberID: "member-badport",
	})

	zeroPortPod := newTestPod("pod-zero-port", "ns", "uid-zeroport", "10.0.0.6", t0, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "0",
		LabelMemberID: "member-zeroport",
	})

	emptyIPPod := newTestPod("pod-empty-ip", "ns", "uid-emptyip", "", t0, map[string]string{
		LabelCluster:  "my-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-emptyip",
	})

	clusterPods := map[types.UID]*v1.Pod{
		validPod.UID:        validPod,
		duplicatePod.UID:    duplicatePod,
		terminatingPod.UID:  terminatingPod,
		noContainersPod.UID: noContainersPod,
		emptyIDPod.UID:      emptyIDPod,
		badPortPod.UID:      badPortPod,
		zeroPortPod.UID:     zeroPortPod,
		emptyIPPod.UID:      emptyIPPod,
	}

	members := mapPodsToMembers(clusterPods, slog.Default())
	require.Len(t, members, 1)
	assert.Equal(t, "member-1", members[0].Id)
	assert.Equal(t, "10.0.0.1", members[0].Host)
	assert.Equal(t, int32(8080), members[0].Port)
	assert.Equal(t, []string{"a", "b"}, members[0].Kinds)
}

func waitForTopology(t *testing.T, ch <-chan *cluster.ClusterTopology, pred func(*cluster.ClusterTopology) bool) *cluster.ClusterTopology {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case topo := <-ch:
			if pred(topo) {
				return topo
			}
		case <-deadline:
			t.Fatal("timed out waiting for expected cluster topology")
			return nil
		}
	}
}

func topologyHasMember(topo *cluster.ClusterTopology, id string) bool {
	for _, m := range topo.Members {
		if m.Id == id {
			return true
		}
	}
	return false
}

func TestWatchPods_ListResyncPurgesGhostPodsAndHandlesWatchError(t *testing.T) {
	now := time.Now()
	podA := newTestPod("pod-a", "actors-ns", "uid-a", "10.0.0.1", now, map[string]string{
		LabelCluster:  "prod-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-a",
	})
	podB := newTestPod("pod-b", "actors-ns", "uid-b", "10.0.0.2", now.Add(time.Second), map[string]string{
		LabelCluster:  "prod-cluster",
		LabelPort:     "8080",
		LabelMemberID: "member-b",
	})

	client := fake.NewSimpleClientset(podA, podB)

	watch1 := watch.NewFake()
	watch2 := watch.NewFake()
	var watchCount atomic.Int32
	client.PrependWatchReactor("pods", func(k8stesting.Action) (bool, watch.Interface, error) {
		n := watchCount.Add(1)
		if n == 1 {
			return true, watch1, nil
		}
		return true, watch2, nil
	})

	p, err := NewWithClient(client,
		WithNamespace("actors-ns"),
		WithPodName("pod-a"),
		WithRetryBackoff(10*time.Millisecond, 50*time.Millisecond),
	)
	require.NoError(t, err)

	c := newClusterForTest("prod-cluster", "10.0.0.1:8080", p, disthash.New())
	topologies := make(chan *cluster.ClusterTopology, 16)
	c.ActorSystem.EventStream.Subscribe(func(evt interface{}) {
		if topo, ok := evt.(*cluster.ClusterTopology); ok {
			topologies <- topo
		}
	})

	require.NoError(t, p.StartClient(c))
	defer func() { _ = p.Shutdown(true) }()

	// Initial List should discover both podA and podB.
	waitForTopology(t, topologies, func(topo *cluster.ClusterTopology) bool {
		return len(topo.Members) == 2 && topologyHasMember(topo, "member-a") && topologyHasMember(topo, "member-b")
	})

	// Delete podB from API server WITHOUT delivering a watch.Deleted event,
	// then send a watch.Error event to force a reconnect + List resync.
	require.NoError(t, client.CoreV1().Pods("actors-ns").Delete(context.Background(), "pod-b", metav1.DeleteOptions{}))
	watch1.Error(&metav1.Status{
		Status:  metav1.StatusFailure,
		Message: "too old resource version",
		Reason:  metav1.StatusReasonExpired,
		Code:    410,
	})

	// After reconnect + List resync, ghost podB must be purged and only podA remains.
	waitForTopology(t, topologies, func(topo *cluster.ClusterTopology) bool {
		return len(topo.Members) == 1 && topologyHasMember(topo, "member-a") && !topologyHasMember(topo, "member-b")
	})
	require.Eventually(t, func() bool {
		return watchCount.Load() >= 2
	}, 2*time.Second, 10*time.Millisecond)
}

func TestWatchPods_ImmediateWatchErrorBacksOff(t *testing.T) {
	client := fake.NewSimpleClientset()
	var watchAttempts atomic.Int32
	client.PrependWatchReactor("pods", func(k8stesting.Action) (bool, watch.Interface, error) {
		watchAttempts.Add(1)
		fw := watch.NewFakeWithChanSize(1, false)
		fw.Error(&metav1.Status{
			Status:  metav1.StatusFailure,
			Message: "immediate watch error",
			Code:    500,
		})
		return true, fw, nil
	})

	p, err := NewWithClient(client,
		WithNamespace("actors-ns"),
		WithRetryBackoff(40*time.Millisecond, 200*time.Millisecond),
	)
	require.NoError(t, err)

	c := newClusterForTest("prod-cluster", "10.0.0.1:8080", p, disthash.New())
	require.NoError(t, p.StartClient(c))
	defer func() { _ = p.Shutdown(true) }()

	// With exponential backoff (40ms -> 80ms -> 160ms), in 220ms there should be 3-4 attempts,
	// not 6+ attempts as if backoff were reset to 40ms on every immediate watch.Error.
	time.Sleep(220 * time.Millisecond)
	attempts := watchAttempts.Load()
	assert.GreaterOrEqual(t, attempts, int32(2))
	assert.LessOrEqual(t, attempts, int32(4))
}

func TestWatchPods_RelabeledPodRemovedFromCluster(t *testing.T) {
	now := time.Now()
	podA := newTestPod("pod-a", "actors-ns", "uid-a", "10.0.0.1", now, map[string]string{
		LabelCluster:  "cluster-a",
		LabelPort:     "8080",
		LabelMemberID: "member-a",
	})

	client := fake.NewSimpleClientset(podA)
	fakeWatch := watch.NewFake()
	client.PrependWatchReactor("pods", k8stesting.DefaultWatchReactor(fakeWatch, nil))

	p, err := NewWithClient(client,
		WithNamespace("actors-ns"),
		WithRetryBackoff(10*time.Millisecond, 50*time.Millisecond),
	)
	require.NoError(t, err)

	c := newClusterForTest("cluster-a", "10.0.0.1:8080", p, disthash.New())
	topologies := make(chan *cluster.ClusterTopology, 16)
	c.ActorSystem.EventStream.Subscribe(func(evt interface{}) {
		if topo, ok := evt.(*cluster.ClusterTopology); ok {
			topologies <- topo
		}
	})

	require.NoError(t, p.StartClient(c))
	defer func() { _ = p.Shutdown(true) }()

	waitForTopology(t, topologies, func(topo *cluster.ClusterTopology) bool {
		return len(topo.Members) == 1 && topologyHasMember(topo, "member-a")
	})

	// Simulate podA being relabeled to another cluster: kube-apiserver emits Deleted
	// carrying the pod's new cluster label.
	relabeled := podA.DeepCopy()
	relabeled.Labels[LabelCluster] = "cluster-b"
	fakeWatch.Delete(relabeled)

	waitForTopology(t, topologies, func(topo *cluster.ClusterTopology) bool {
		return len(topo.Members) == 0
	})
}

func TestMonitorActor_RegisterRetryUsesBackoffAndStopsOnShutdown(t *testing.T) {
	client := fake.NewSimpleClientset()
	var getAttempts atomic.Int32
	client.PrependReactor("get", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		getAttempts.Add(1)
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "pod-1", fmt.Errorf("rbac denied"))
	})

	fakeWatch := watch.NewFake()
	client.PrependWatchReactor("pods", k8stesting.DefaultWatchReactor(fakeWatch, nil))

	p, err := NewWithClient(client,
		WithNamespace("actors-ns"),
		WithPodName("pod-1"),
		WithRetryBackoff(30*time.Millisecond, 120*time.Millisecond),
	)
	require.NoError(t, err)

	c := newClusterForTest("prod-cluster", "10.0.0.1:8080", p, disthash.New())
	require.NoError(t, p.StartMember(c))

	require.Eventually(t, func() bool {
		return getAttempts.Load() >= 2
	}, 2*time.Second, 10*time.Millisecond)
	assert.LessOrEqual(t, getAttempts.Load(), int32(6))

	start := time.Now()
	require.NoError(t, p.Shutdown(true))
	assert.Less(t, time.Since(start), 2*time.Second, "Shutdown must not be starved by register retries")

	// Confirm no further retries fire after Shutdown.
	attemptsAtShutdown := getAttempts.Load()
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, attemptsAtShutdown, getAttempts.Load())
}
