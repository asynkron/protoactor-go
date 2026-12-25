package k8s

import (
	"context"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/identitylookup/disthash"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func newClusterForTest(name string, addr string, cp cluster.ClusterProvider, id cluster.IdentityLookup) *cluster.Cluster {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		panic(err)
	}
	port, _ := strconv.Atoi(portText)
	config := cluster.Configure(name, cp, id, remote.Configure(host, port, remote.WithAuthentication("test-only-cluster-secret-000000000000")))
	system := actor.NewActorSystem()
	c := cluster.New(system, config)
	system.ProcessRegistry.Address = addr

	return c
}

func TestStartMember(t *testing.T) {
	if testing.Short() || os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		t.Skip("requires an in-cluster Kubernetes service account and own pod")
	}
	p, err := New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Shutdown(true) })
	c := newClusterForTest("k8scluster", "127.0.0.1:8000", p, disthash.New())
	joined := make(chan *cluster.Member, 1)
	subscription := c.ActorSystem.EventStream.Subscribe(func(event any) {
		if topology, ok := event.(*cluster.ClusterTopology); ok {
			for _, member := range topology.Joined {
				if member.Id == c.ActorSystem.ID {
					joined <- member
				}
			}
		}
	})
	t.Cleanup(func() { c.ActorSystem.EventStream.Unsubscribe(subscription) })
	require.NoError(t, p.StartMember(c))
	select {
	case member := <-joined:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		pod, err := p.client.CoreV1().Pods(p.namespace).Get(ctx, p.podName, metav1.GetOptions{})
		require.NoError(t, err)
		require.Equal(t, c.ActorSystem.ID, member.Id)
		require.Equal(t, pod.Status.PodIP, member.Host)
		require.Equal(t, int32(8000), member.Port)
		require.Empty(t, member.Kinds)
	case <-time.After(10 * time.Second):
		t.Fatal("own member did not join the cluster")
	}
}

func TestUpdateMemberState_DoesNotReregisterAfterShutdown(t *testing.T) {
	if testing.Short() || os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		t.Skip("requires an in-cluster Kubernetes service account and own pod")
	}
	p, err := New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Shutdown(true) })
	c := newClusterForTest("k8scluster4", "127.0.0.1:8001", p, disthash.New())
	require.NoError(t, p.StartMember(c))
	require.NoError(t, p.Shutdown(true))
	require.ErrorIs(t, p.StartMember(c), ErrProviderShuttingDown)
}
