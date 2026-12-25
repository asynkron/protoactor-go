package zk

import (
	"os"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/identitylookup/disthash"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

type ZookeeperTestSuite struct {
	suite.Suite
}

func TestZookeeperTestSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Zookeeper integration test in short mode")
	}
	suite.Run(t, new(ZookeeperTestSuite))
}

type ClusterAndSystem struct {
	Cluster           *cluster.Cluster
	System            *actor.ActorSystem
	twoMemberTopology <-chan *cluster.ClusterTopology
}

func (cs *ClusterAndSystem) Shutdown() {
	cs.Cluster.Shutdown(true)
}

func (suite *ZookeeperTestSuite) start(name string, opts ...cluster.ConfigOption) *ClusterAndSystem {
	endpoint := os.Getenv("PROTOACTOR_TEST_ZK_ADDR")
	if endpoint == "" {
		endpoint = "localhost:8000"
	}
	cp, err := New([]string{endpoint})
	suite.Require().NoError(err)
	remoteConfig := remote.Configure("localhost", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000"))
	config := cluster.Configure(name, cp, disthash.New(), remoteConfig, opts...)
	system := actor.NewActorSystem()
	// Subscribe before startup so neither node can publish readiness before its
	// observer exists. Never block the provider's synchronous event publisher.
	topologies := make(chan *cluster.ClusterTopology, 1)
	subscription := system.EventStream.Subscribe(func(event interface{}) {
		if topology, ok := event.(*cluster.ClusterTopology); ok && len(topology.Members) == 2 {
			select {
			case topologies <- topology:
			default:
			}
		}
	})
	suite.T().Cleanup(func() { system.EventStream.Unsubscribe(subscription) })
	c := cluster.New(system, config)
	c.StartMember()
	return &ClusterAndSystem{Cluster: c, System: system, twoMemberTopology: topologies}
}

func (suite *ZookeeperTestSuite) TestEmptyExecute() {
	name := "cluster-" + uuid.NewString()
	suite.start(name).Shutdown()
}

func (suite *ZookeeperTestSuite) TestMultiNodes() {
	props := actor.PropsFromFunc(func(actor.Context) {})
	helloKind := cluster.NewKind("hello", props)

	// Concurrent Quality runs share ZooKeeper, but must not share membership.
	name := "cluster-" + uuid.NewString()
	c1 := suite.start(name, cluster.WithKinds(helloKind))
	defer c1.Shutdown()
	c2 := suite.start(name, cluster.WithKinds(helloKind))
	defer c2.Shutdown()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for _, node := range []*ClusterAndSystem{c1, c2} {
		select {
		case topology := <-node.twoMemberTopology:
			addresses := make([]string, 0, len(topology.Members))
			for _, member := range topology.Members {
				addresses = append(addresses, member.Address())
			}
			suite.Require().ElementsMatch([]string{c1.System.Address(), c2.System.Address()}, addresses)
		case <-deadline.C:
			suite.T().Fatal("ZooKeeper did not publish both test members to each node")
		}
	}
	// Get returns nil on activation failure; observe that public result instead
	// of counting private Started callbacks on another goroutine.
	suite.Require().NotNil(c1.Cluster.Get(`a1`, `hello`))
	suite.Require().NotNil(c2.Cluster.Get(`a2`, `hello`))
}
