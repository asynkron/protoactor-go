package zk

import (
	"os"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/identitylookup/disthash"
	"github.com/asynkron/protoactor-go/remote"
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
	Cluster *cluster.Cluster
	System  *actor.ActorSystem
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
	remoteConfig := remote.Configure("localhost", 0)
	config := cluster.Configure(name, cp, disthash.New(), remoteConfig, opts...)
	system := actor.NewActorSystem()
	c := cluster.New(system, config)
	c.StartMember()
	return &ClusterAndSystem{Cluster: c, System: system}
}

func (suite *ZookeeperTestSuite) TestEmptyExecute() {
	name := `cluster0`
	suite.start(name).Shutdown()
}

func (suite *ZookeeperTestSuite) TestMultiNodes() {
	started := make(chan struct{}, 2)
	props := actor.PropsFromFunc(func(ctx actor.Context) {
		switch ctx.Message().(type) {
		case *actor.Started:
			started <- struct{}{}
		}
	})
	helloKind := cluster.NewKind("hello", props)

	name := `cluster1`
	c1 := suite.start(name, cluster.WithKinds(helloKind))
	defer c1.Shutdown()
	c2 := suite.start(name, cluster.WithKinds(helloKind))
	defer c2.Shutdown()
	c1.Cluster.Get(`a1`, `hello`)
	c2.Cluster.Get(`a2`, `hello`)
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for range 2 {
		select {
		case <-started:
		case <-deadline.C:
			suite.T().Fatal("actors did not finish starting")
		}
	}
	suite.waitForTwoMembers(c1)
	suite.waitForTwoMembers(c2)
}

func (suite *ZookeeperTestSuite) waitForTwoMembers(member *ClusterAndSystem) {
	ready := make(chan struct{}, 1)
	subscription := member.System.EventStream.Subscribe(func(message interface{}) {
		if topology, ok := message.(*cluster.ClusterTopology); ok && len(topology.Members) == 2 {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	})
	defer member.System.EventStream.Unsubscribe(subscription)
	if member.Cluster.MemberList.Members().Len() == 2 {
		return
	}
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	select {
	case <-ready:
	case <-deadline.C:
		suite.T().Fatal("cluster did not observe both members")
	}
}
