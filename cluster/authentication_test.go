package cluster

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster/gossip"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestClusterRequiresAuthenticationBeforeCreatingServices(t *testing.T) {
	for _, remoteConfig := range []*remote.Config{nil, remote.Configure("127.0.0.1", 0)} {
		system := actor.NewActorSystem()
		require.Panics(t, func() { New(system, Configure("missing-auth", nil, nil, remoteConfig)) })
		require.Nil(t, remote.GetRemote(system))
		require.Nil(t, GetCluster(system))
		system.Shutdown()
	}
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	standalone := remote.NewRemote(system, remote.Configure("127.0.0.1", 0))
	standalone.Start()
	t.Cleanup(func() { standalone.Shutdown(false) })
	config := remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000"))
	require.Panics(t, func() { New(system, Configure("existing-endpoint", nil, nil, config)) })
	require.Nil(t, GetCluster(system), "an insecure existing listener must not acquire cluster actors")
	// The public startup methods also reject manually assembled insecure nodes.
	node := &Cluster{ActorSystem: system, Remote: standalone}
	require.Panics(t, node.StartMember)
	require.Panics(t, node.StartClient)
}

// authenticationTopicSnapshot is a mailbox barrier that observes real topic state.
type authenticationTopicSnapshot struct{}

func TestClusterRemotingAdmissionProtectsStateAndDelivery(t *testing.T) {
	const secret = "test-only-cluster-secret-000000000000"
	for _, scenario := range []struct {
		name       string
		tokens     []string
		senderKind string
		authorized bool
	}{
		{name: "missing senderless"},
		{name: "missing forged member", senderKind: "member"},
		{name: "missing forged local", senderKind: "local"},
		{name: "wrong senderless", tokens: []string{"wrong-cluster-secret-000000000000000"}},
		{name: "wrong forged member", tokens: []string{"wrong-cluster-secret-000000000000000"}, senderKind: "member"},
		{name: "wrong forged local", tokens: []string{"wrong-cluster-secret-000000000000000"}, senderKind: "local"},
		{name: "ambiguous credentials", tokens: []string{secret, secret}, senderKind: "local"},
		{name: "authorized senderless", tokens: []string{secret}, authorized: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			cluster := newClusterForTest(t.Name(), nil)
			t.Cleanup(func() { cluster.Shutdown(false) })
			cluster.Config.GossipInterval = 0
			cluster.Remote.Start()
			require.NoError(t, cluster.Gossip.StartGossiping())
			cluster.PubSub.Start()
			system := cluster.ActorSystem
			host, port, err := system.GetHostPort()
			require.NoError(t, err)
			known := &Member{Id: "known-peer", Host: "known-peer.invalid", Port: 1234}
			cluster.MemberList.UpdateClusterTopology(Members{
				{Id: system.ID, Host: host, Port: int32(port)}, known,
			})
			// Synchronize the provider snapshot before any ingress attempts.
			_, err = cluster.Gossip.GetState(TopologyKey)
			require.NoError(t, err)

			delivered := make(chan string, 8)
			subscriber := func() *actor.PID {
				return system.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
					if message, ok := ctx.Message().(*wrapperspb.StringValue); ok {
						delivered <- message.Value
					}
				}))
			}
			original := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: subscriber()}}
			injected := &SubscriberIdentity{Identity: &SubscriberIdentity_Pid{Pid: subscriber()}}
			topic := NewTopicActor(&pubsubSubscriptionStore{subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{original}}}, system.Logger())
			props := actor.PropsFromFunc(func(ctx actor.Context) {
				if _, ok := ctx.Message().(authenticationTopicSnapshot); ok {
					ctx.Respond(len(topic.subscribers))
					return
				}
				topic.Receive(ctx)
			})
			topicPID := system.Root.Spawn(WithClusterIdentity(props, NewClusterIdentity("orders", TopicActorKind)))
			subscriptionCount := func() int {
				result, err := system.Root.RequestFuture(topicPID, authenticationTopicSnapshot{}, 5*time.Second).Result()
				require.NoError(t, err)
				return result.(int)
			}
			require.Equal(t, 1, subscriptionCount())

			topology, err := anypb.New(&ClusterTopology{Blocked: []string{"victim"}})
			require.NoError(t, err)
			batch := &remote.MessageBatch{}
			add := func(target string, message any) {
				if serializable, ok := message.(remote.RootSerializable); ok {
					message, err = serializable.Serialize()
					require.NoError(t, err)
				}
				data, typeName, err := remote.Serialize(message, 0)
				require.NoError(t, err)
				index := int32(len(batch.Envelopes))
				batch.Targets = append(batch.Targets, target)
				batch.TypeNames = append(batch.TypeNames, typeName)
				batch.Envelopes = append(batch.Envelopes, &remote.MessageEnvelope{Target: index, TypeId: index, MessageData: data})
			}
			add(DefaultGossipActorName, &gossip.GossipRequest{MemberId: known.Id, State: &GossipState{Members: map[string]*GossipMemberState{
				known.Id: {Values: map[string]*GossipKeyValue{TopologyKey: {SequenceNumber: 1, Value: topology}}},
			}}})
			add("eventstream", &ClusterTopology{Blocked: []string{"victim"}})
			add(topicPID.Id, &SubscribeRequest{Subscriber: injected})
			add(topicPID.Id, &PubSubBatch{Envelopes: []proto.Message{wrapperspb.String("topic")}})
			add(PubSubDeliveryName, &DeliverBatchRequest{
				Subscribers: &Subscribers{Subscribers: []*SubscriberIdentity{original}},
				PubSubBatch: &PubSubBatch{Envelopes: []proto.Message{wrapperspb.String("direct")}}, Topic: "orders",
			})
			if scenario.senderKind != "" {
				address := known.Address()
				if scenario.senderKind == "local" {
					address = system.Address()
				}
				batch.Senders = []*actor.PID{actor.NewPID(address, "forged-reply")}
				for _, envelope := range batch.Envelopes {
					envelope.Sender = 1
					envelope.SenderRequestId = 42
					envelope.MessageHeader = &remote.MessageHeader{HeaderData: map[string]string{"claimed-member": known.Id}}
				}
			}

			conn, err := grpc.NewClient(system.Address(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			ctx = metadata.NewOutgoingContext(ctx, metadata.MD{"protoactor-remoting-token": scenario.tokens})
			stream, err := remote.NewRemotingClient(conn).Receive(ctx)
			require.NoError(t, err)
			// Even the handshake impersonates a known member at the local address.
			handshake := &remote.RemoteMessage{MessageType: &remote.RemoteMessage_ConnectRequest{ConnectRequest: &remote.ConnectRequest{
				ConnectionType: &remote.ConnectRequest_ServerConnection{ServerConnection: &remote.ServerConnection{MemberId: known.Id, Address: system.Address()}},
			}}}
			if err := stream.Send(handshake); err != nil {
				require.ErrorIs(t, err, io.EOF)
			}
			if scenario.authorized {
				response, err := stream.Recv()
				require.NoError(t, err)
				require.NotNil(t, response.GetConnectResponse())
			}
			if err := stream.Send(&remote.RemoteMessage{MessageType: &remote.RemoteMessage_MessageBatch{MessageBatch: batch}}); err != nil {
				require.ErrorIs(t, err, io.EOF)
			}
			_ = stream.CloseSend()
			_, err = stream.Recv()
			if scenario.authorized {
				require.ErrorIs(t, err, io.EOF) // All batch entries have now crossed dispatch.
			} else {
				require.Equal(t, codes.Unauthenticated, status.Code(err))
			}
			state, err := cluster.Gossip.GetState(TopologyKey)
			require.NoError(t, err)
			if !scenario.authorized {
				require.NotContains(t, state, known.Id)
				require.False(t, cluster.Remote.BlockList().IsBlocked("victim"))
				require.Equal(t, 1, subscriptionCount())
				require.Empty(t, delivered)
				return
			}
			require.Contains(t, state, known.Id)
			require.True(t, cluster.Remote.BlockList().IsBlocked("victim"))
			require.False(t, cluster.Remote.BlockList().IsBlocked(system.ID))
			require.Equal(t, 2, subscriptionCount())
			var values []string
			for range 3 {
				select {
				case value := <-delivered:
					values = append(values, value)
				case <-ctx.Done():
					t.Fatal("authorized topic/direct delivery did not complete")
				}
			}
			require.ElementsMatch(t, []string{"topic", "topic", "direct"}, values)
		})
	}
}
