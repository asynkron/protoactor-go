package remote

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestConfigOptions_AppendInsteadOfOverwriteAndDefaults(t *testing.T) {
	cfg := Configure("127.0.0.1", 0,
		WithServerOptions(grpc.MaxRecvMsgSize(1024)),
		WithServerOptions(grpc.MaxSendMsgSize(2048)),
		WithDialOptions(grpc.WithAuthority("first")),
		WithDialOptions(grpc.WithUserAgent("second")),
		WithCallOptions(grpc.MaxCallRecvMsgSize(1024)),
		WithCallOptions(grpc.MaxCallSendMsgSize(2048)),
	)

	assert.Len(t, cfg.ServerOptions, 2, "WithServerOptions must append instead of overwriting")
	assert.Len(t, cfg.DialOptions, 2, "WithDialOptions must append instead of overwriting")
	assert.Len(t, cfg.CallOptions, 2, "WithCallOptions must append instead of overwriting")
	assert.Equal(t, defaultEndpointWriterQueueSize, cfg.EndpointWriterQueueSize)
	assert.Equal(t, defaultMaxBatchEnvelopes, cfg.MaxBatchEnvelopes)
	assert.Equal(t, defaultHandshakeTimeout, cfg.HandshakeTimeout)
	assert.Equal(t, uint32(defaultMaxConcurrentStreams), cfg.MaxConcurrentStreams)
}

func TestEndpointReader_RequiresConnectHandshakeBeforeMessageBatch(t *testing.T) {
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	r := NewRemote(sys, Configure("127.0.0.1", 0))
	r.Start()
	defer r.Shutdown(true)

	conn, err := grpc.NewClient(sys.Address(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	stream, err := NewRemotingClient(conn).Receive(ctx)
	require.NoError(t, err)

	// Send MessageBatch before ConnectRequest; server must reject with FailedPrecondition.
	require.NoError(t, stream.Send(&RemoteMessage{
		MessageType: &RemoteMessage_MessageBatch{
			MessageBatch: &MessageBatch{},
		},
	}))

	_, err = stream.Recv()
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestEndpointReader_EnforcesBlockListOnConnectAndMidSession(t *testing.T) {
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	r := NewRemote(sys, Configure("127.0.0.1", 0))
	r.Start()
	defer r.Shutdown(true)

	r.BlockList().Block("blocked-peer")

	conn, err := grpc.NewClient(sys.Address(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	client := NewRemotingClient(conn)

	// 1. Blocked member must receive ConnectResponse{Blocked: true} and then PermissionDenied.
	ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel1()
	s1, err := client.Receive(ctx1)
	require.NoError(t, err)
	require.NoError(t, s1.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{MemberId: "blocked-peer", Address: "127.0.0.1:9991"},
				},
			},
		},
	}))
	resp, err := s1.Recv()
	require.NoError(t, err)
	require.NotNil(t, resp.GetConnectResponse())
	assert.True(t, resp.GetConnectResponse().Blocked)

	_, err = s1.Recv()
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// 2. Empty MemberId must be rejected with InvalidArgument.
	ctxEmpty, cancelEmpty := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelEmpty()
	sEmpty, err := client.Receive(ctxEmpty)
	require.NoError(t, err)
	require.NoError(t, sEmpty.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{MemberId: "", Address: "127.0.0.1:9990"},
				},
			},
		},
	}))
	_, err = sEmpty.Recv()
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// 3. Duplicate ConnectRequest on an active stream must be rejected (cannot re-identify to bypass BlockList).
	ctxDup, cancelDup := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelDup()
	sDup, err := client.Receive(ctxDup)
	require.NoError(t, err)
	require.NoError(t, sDup.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{MemberId: "peer-dup", Address: "127.0.0.1:9993"},
				},
			},
		},
	}))
	resp, err = sDup.Recv()
	require.NoError(t, err)
	assert.False(t, resp.GetConnectResponse().Blocked)
	require.NoError(t, sDup.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{MemberId: "other-peer", Address: "127.0.0.1:9993"},
				},
			},
		},
	}))
	_, err = sDup.Recv()
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	// 4. Member blocked mid-session must be rejected on its next MessageBatch.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	s2, err := client.Receive(ctx2)
	require.NoError(t, err)
	require.NoError(t, s2.Send(&RemoteMessage{
		MessageType: &RemoteMessage_ConnectRequest{
			ConnectRequest: &ConnectRequest{
				ConnectionType: &ConnectRequest_ServerConnection{
					ServerConnection: &ServerConnection{MemberId: "peer-2", Address: "127.0.0.1:9992"},
				},
			},
		},
	}))
	resp, err = s2.Recv()
	require.NoError(t, err)
	assert.False(t, resp.GetConnectResponse().Blocked)

	r.BlockList().Block("peer-2")
	require.NoError(t, s2.Send(&RemoteMessage{
		MessageType: &RemoteMessage_MessageBatch{
			MessageBatch: &MessageBatch{},
		},
	}))
	_, err = s2.Recv()
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// TestEndpointWriter_HonorsBlockedResponseWithoutRetrying checks that a blocked
// handshake terminates the endpoint without another protocol attempt.
func TestEndpointWriter_HonorsBlockedResponseWithoutRetrying(t *testing.T) {
	var handshakes atomic.Int32
	serverSys := actor.NewActorSystem()
	t.Cleanup(serverSys.Shutdown)
	server := NewRemote(serverSys, Configure("127.0.0.1", 0, WithAuthentication("test-only-remote-secret-0000000000000"), WithServerOptions(
		grpc.ChainStreamInterceptor(func(srv interface{}, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			handshakes.Add(1)
			return handler(srv, stream)
		}),
	)))
	server.Start()
	defer server.Shutdown(true)

	clientSys := actor.NewActorSystem()
	t.Cleanup(clientSys.Shutdown)
	client := NewRemote(clientSys, Configure("127.0.0.1", 0, WithAuthentication("test-only-remote-secret-0000000000000")))
	client.Start()
	defer client.Shutdown(true)

	// Block clientSys on serverSys before client attempts to connect.
	server.BlockList().Block(clientSys.ID)

	terminatedCh := make(chan string, 1)
	sub := clientSys.EventStream.Subscribe(func(evt interface{}) {
		if te, ok := evt.(*EndpointTerminatedEvent); ok {
			select {
			case terminatedCh <- te.Address:
			default:
			}
		}
	})
	defer clientSys.EventStream.Unsubscribe(sub)

	clientSys.Root.Send(actor.NewPID(serverSys.Address(), "some-actor"), &ActorPidRequest{Kind: "k"})

	select {
	case addr := <-terminatedCh:
		assert.Equal(t, serverSys.Address(), addr)
		// Termination follows the completed attempt loop. Count actual protocol
		// attempts instead of treating machine speed as proof of no retries.
		assert.Equal(t, int32(1), handshakes.Load(), "a blocklist rejection must not be retried")
	case <-time.After(10 * time.Second):
		t.Fatal("expected EndpointTerminatedEvent when remote rejects blocked member")
	}
}

func TestEndpointReader_ProtectsInfrastructureActorsAndBatchLimits(t *testing.T) {
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	r := NewRemote(sys, Configure("127.0.0.1", 0, WithMaxBatchEnvelopes(2)))
	r.Start()
	defer r.Shutdown(true)

	// 1. Batch exceeding MaxBatchEnvelopes must be rejected with ResourceExhausted.
	err := r.edpReader.onMessageBatch(&MessageBatch{
		Envelopes: []*MessageEnvelope{{}, {}, {}},
	})
	require.Error(t, err)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))

	// 2. Remote Stop and PoisonPill targeting protected "activator" must be blocked.
	stopData, stopType, err := Serialize(&actor.Stop{}, DefaultSerializerID)
	require.NoError(t, err)
	poisonData, poisonType, err := Serialize(&actor.PoisonPill{}, DefaultSerializerID)
	require.NoError(t, err)

	err = r.edpReader.onMessageBatch(&MessageBatch{
		TypeNames: []string{stopType, poisonType},
		Targets:   []string{"activator"},
		Envelopes: []*MessageEnvelope{
			{Target: 0, TypeId: 0, MessageData: stopData},
			{Target: 0, TypeId: 1, MessageData: poisonData},
		},
	})
	require.NoError(t, err)

	// Activator must still be alive and respond to Ping.
	res, err := sys.Root.RequestFuture(r.edpManager.activator, &Ping{}, time.Second).Result()
	require.NoError(t, err)
	assert.IsType(t, &Pong{}, res)

	// Positive control: remote Stop MUST still stop a normal user actor.
	userStopped := make(chan struct{}, 1)
	userPID, err := sys.Root.SpawnNamed(actor.PropsFromFunc(func(ctx actor.Context) {
		if _, ok := ctx.Message().(*actor.Stopped); ok {
			userStopped <- struct{}{}
		}
	}), "guardian-service")
	require.NoError(t, err)
	err = r.edpReader.onMessageBatch(&MessageBatch{
		TypeNames: []string{stopType},
		Targets:   []string{userPID.Id},
		Envelopes: []*MessageEnvelope{
			{Target: 0, TypeId: 0, MessageData: stopData},
		},
	})
	require.NoError(t, err)
	select {
	case <-userStopped:
	case <-time.After(time.Second):
		t.Fatal("expected normal user actor to be stopped by remote Stop")
	}

	// 3. Remote cluster.ClusterTopology targeting local "eventstream" must be dropped,
	// while non-ClusterTopology broadcast events still pass through.
	var topologyEvents atomic.Int32
	var customEvents atomic.Int32
	sub := sys.EventStream.Subscribe(func(evt interface{}) {
		if jm, ok := evt.(*JSONMessage); ok {
			switch jm.TypeName {
			case "cluster.ClusterTopology":
				topologyEvents.Add(1)
			case "app.CustomBroadcast":
				customEvents.Add(1)
			}
		}
	})
	defer sys.EventStream.Unsubscribe(sub)

	for _, target := range []string{"eventstream", "$eventstream"} {
		err = r.edpReader.onMessageBatch(&MessageBatch{
			TypeNames: []string{"cluster.ClusterTopology", "app.CustomBroadcast"},
			Targets:   []string{target},
			Envelopes: []*MessageEnvelope{
				{Target: 0, TypeId: 0, SerializerId: 1, MessageData: []byte(`{}`)},
				{Target: 0, TypeId: 1, SerializerId: 1, MessageData: []byte(`{}`)},
			},
		})
		require.NoError(t, err)
	}
	assert.Equal(t, int32(0), topologyEvents.Load())
	assert.Equal(t, int32(2), customEvents.Load())
}

func TestEndpointWatcher_IgnoresUnrequestedRemoteTerminate(t *testing.T) {
	peerSys := actor.NewActorSystem()
	t.Cleanup(peerSys.Shutdown)
	peer := NewRemote(peerSys, Configure("127.0.0.1", 0))
	peer.Start()
	defer peer.Shutdown(true)

	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	cfg := Configure("127.0.0.1", 0)
	cfg.MaxRetryCount = 1
	r := NewRemote(sys, cfg)
	r.Start()
	defer r.Shutdown(true)

	terminatedCh := make(chan *actor.PID, 2)
	watcherPID := sys.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if msg, ok := ctx.Message().(*actor.Terminated); ok {
			terminatedCh <- msg.Who
		}
	}))
	defer func() { _ = sys.Root.StopFuture(watcherPID).Wait() }()

	ewPID := sys.Root.Spawn(actor.PropsFromProducer(newEndpointWatcher(r, peerSys.Address())))
	defer func() { _ = sys.Root.StopFuture(ewPID).Wait() }()

	watchee := actor.NewPID(peerSys.Address(), "remote-worker")

	// Unrequested remoteTerminate must NOT deliver *actor.Terminated to watcherPID.
	sys.Root.Send(ewPID, &remoteTerminate{Watcher: watcherPID, Watchee: watchee})
	select {
	case who := <-terminatedCh:
		t.Fatalf("unexpected Terminated received for unwatched actor %v", who)
	case <-time.After(100 * time.Millisecond):
	}

	// Register watch, then send remoteTerminate; Terminated MUST be delivered.
	sys.Root.Send(ewPID, &remoteWatch{Watcher: watcherPID, Watchee: watchee})
	sys.Root.Send(ewPID, &remoteTerminate{Watcher: watcherPID, Watchee: watchee})
	select {
	case who := <-terminatedCh:
		assert.True(t, watchee.Equal(who))
	case <-time.After(time.Second):
		t.Fatal("expected Terminated after matching remoteWatch")
	}
}

// The transport accepts the request but leaves the handshake response pending.
// Cancellation must come from the production handshake timer, not the fixture.
type stalledHandshakeStream struct {
	grpc.ClientStream
	ctx context.Context
}

// Context returns the production handshake cancellation context.
func (s *stalledHandshakeStream) Context() context.Context { return s.ctx }

// SendMsg accepts the request without involving connection establishment.
func (*stalledHandshakeStream) SendMsg(any) error { return nil }

// RecvMsg leaves the response pending until the writer cancels the handshake.
func (s *stalledHandshakeStream) RecvMsg(any) error {
	<-s.ctx.Done()
	return status.FromContextError(s.ctx.Err()).Err()
}

func TestEndpointWriterHandshakeTimeout(t *testing.T) {
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	var connection *grpc.ClientConn
	var handshakeContext context.Context
	cfg := Configure("127.0.0.1", 0, WithHandshakeTimeout(250*time.Millisecond),
		WithDialOptions(grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithStreamInterceptor(func(ctx context.Context, _ *grpc.StreamDesc, conn *grpc.ClientConn, _ string, _ grpc.Streamer, _ ...grpc.CallOption) (grpc.ClientStream, error) {
				connection = conn
				handshakeContext = ctx
				return &stalledHandshakeStream{ctx: ctx}, nil
			})))
	// The interceptor removes socket/HTTP2 setup from the timeout scenario.
	writer := &endpointWriter{config: cfg, address: "passthrough:///handshake-test", remote: NewRemote(sys, cfg)}
	err := writer.initializeInternal()
	require.Error(t, err)
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
	require.NotNil(t, handshakeContext)
	require.ErrorIs(t, handshakeContext.Err(), context.Canceled)
	require.NotNil(t, connection)
	require.Equal(t, connectivity.Shutdown, connection.GetState(), "failed handshake must close its owned connection")
}

func TestEndpointWriterCredentialsBundle(t *testing.T) {
	const secret = "test-only-remote-secret-0000000000000"
	sys := actor.NewActorSystem()
	t.Cleanup(sys.Shutdown)
	server := NewRemote(sys, Configure("127.0.0.1", 0, WithAuthentication(secret)))
	server.Start()
	defer server.Shutdown(true)
	client := actor.NewActorSystem()
	t.Cleanup(client.Shutdown)
	cfg := Configure("127.0.0.1", 0,
		WithAuthentication(secret),
		WithDialOptions(grpc.WithCredentialsBundle(insecure.NewBundle())),
		WithDialOptions(grpc.WithUserAgent("bundle-test")))
	writer := &endpointWriter{config: cfg, address: sys.Address(), remote: NewRemote(client, cfg)}
	require.NoError(t, writer.initializeInternal())
	writer.closeClientConn()
}

// watchRegistration reports when the target mailbox has actually received Watch.
type watchRegistration struct{ registered chan struct{} }

func (*watchRegistration) MailboxStarted()   {}
func (*watchRegistration) MailboxEmpty()     {}
func (*watchRegistration) MessagePosted(any) {}
func (w *watchRegistration) MessageReceived(message any) {
	if _, ok := message.(*actor.Watch); ok {
		select {
		case w.registered <- struct{}{}:
		default:
		}
	}
}

func TestRemoteWatchImmediatelyFollowedByStop(t *testing.T) {
	start := func() *Remote {
		system := actor.NewActorSystem()
		t.Cleanup(system.Shutdown)
		transport := NewRemote(system, Configure("127.0.0.1", 0))
		transport.Start()
		t.Cleanup(func() { transport.Shutdown(true) })
		return transport
	}
	server, client := start(), start()
	for _, mode := range []string{"direct", "StopFuture"} {
		t.Run(mode, func(t *testing.T) {
			local := server.actorSystem.Root.Spawn(actor.PropsFromFunc(func(actor.Context) {}))
			target := actor.NewPID(server.actorSystem.Address(), local.Id)
			var stopped actor.Future
			if mode == "direct" {
				stopped = actor.NewFuture(client.actorSystem, 5*time.Second)
				client.SendMessage(target, nil, &actor.Watch{Watcher: stopped.PID()}, nil, -1)
				client.actorSystem.Root.Stop(target)
			} else {
				stopped = client.actorSystem.Root.StopFuture(target)
			}
			result, err := stopped.Result()
			require.NoError(t, err)
			notice, ok := result.(*actor.Terminated)
			require.True(t, ok)
			require.Equal(t, actor.TerminatedReason_Stopped, notice.Why)
			require.True(t, target.Equal(notice.Who))
		})
	}
}

func TestRemoteWatchAddressAlias(t *testing.T) {
	for _, tc := range []struct {
		name, host   string
		connectFirst bool
	}{
		{"advertised", "127.0.0.1", false},
		{"alias", "localhost", false},
		{"alias_with_advertised_connection", "localhost", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := func() *actor.ActorSystem {
				sys := actor.NewActorSystem()
				t.Cleanup(sys.Shutdown)
				r := NewRemote(sys, Configure("127.0.0.1", 0))
				r.Start()
				t.Cleanup(func() { r.Shutdown(true) })
				return sys
			}
			server, client := start(), start()
			notice := &watchRegistration{registered: make(chan struct{}, 1)}
			target := server.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				if _, ok := ctx.Message().(*ActorPidRequest); ok {
					ctx.Respond(&ActorPidResponse{Pid: ctx.Self()})
				}
			}, actor.WithMailbox(actor.Unbounded(notice))))
			if tc.connectFirst {
				// Traffic to the advertised address creates an independent
				// endpoint whose watcher has no record of the alias watch.
				pid := actor.NewPID(server.Address(), target.Id)
				reply, err := client.Root.RequestFuture(pid, &ActorPidRequest{}, 5*time.Second).Result()
				require.NoError(t, err)
				require.IsType(t, &ActorPidResponse{}, reply)
			}
			_, port, err := net.SplitHostPort(server.Address())
			require.NoError(t, err)
			watched := actor.NewPID(net.JoinHostPort(tc.host, port), target.Id)
			terminated := make(chan *actor.Terminated, 1)
			watcher := client.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				switch msg := ctx.Message().(type) {
				case *actor.Started:
					ctx.Watch(watched)
				case *actor.Terminated:
					terminated <- msg
				}
			}))
			defer client.Root.Stop(watcher)
			select {
			case <-notice.registered:
			case <-time.After(5 * time.Second):
				t.Fatal("target did not receive Watch")
			}
			server.Root.Stop(target)
			select {
			case msg := <-terminated:
				require.Equal(t, actor.TerminatedReason_Stopped, msg.Why)
				require.True(t, watched.Equal(msg.Who), "expected the registered address, got %v", msg.Who)
			case <-time.After(5 * time.Second):
				t.Fatal("registered watch did not receive Terminated")
			}
		})
	}
}
