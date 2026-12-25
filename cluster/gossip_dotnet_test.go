//go:build dotnet

package cluster

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster/gossip"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// TestDotNetLoopback uses a real Proto.Cluster peer. See testdata/gossip-dotnet/README.md.
func TestDotNetLoopback(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 85*time.Second)
	defer cancel()
	assembly := os.Getenv("PROTOACTOR_DOTNET_FIXTURE")
	if assembly == "" {
		assembly = "testdata/gossip-dotnet/bin/Release/net8.0/GossipInterop.dll"
	}
	cmd := exec.CommandContext(ctx, "dotnet", assembly)
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	cmd.Stderr = os.Stderr
	require.NoError(t, cmd.Start())
	defer func() {
		_ = in.Close()
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	scanner := bufio.NewScanner(out)
	get := func(prefix string) []string {
		for scanner.Scan() {
			line := scanner.Text()
			t.Logf("dotnet: %s", line)
			if strings.HasPrefix(line, prefix+" ") {
				fields := strings.Fields(line)
				require.GreaterOrEqual(t, len(fields), 2)
				return fields
			}
		}
		t.Fatalf("no %s from dotnet: %v", prefix, scanner.Err())
		return nil
	}
	ready := get("READY")
	require.Len(t, ready, 3)
	host, portStr, err := net.SplitHostPort(ready[2])
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)
	other := &Member{Id: ready[1], Host: host, Port: int32(port)}
	c := newClusterForTest("interop", nil)
	c.Remote.Start()
	defer c.ActorSystem.Shutdown()
	defer c.Remote.Shutdown(true)
	require.NoError(t, c.Gossip.StartGossiping())
	defer c.Gossip.Shutdown()
	c.MemberList.InitializeTopologyConsensus()
	h, p, err := c.ActorSystem.GetHostPort()
	require.NoError(t, err)
	self := &Member{Id: c.ActorSystem.ID, Host: h, Port: int32(p)}
	c.MemberList.UpdateClusterTopology(Members{other, self})
	t.Log("go", self, c.MemberList.Members().TopologyHash())
	require.NoError(t, c.Gossip.SetStateRequest("interop.go", wrapperspb.String("from-go")))
	request := &gossip.GossipRequest{MemberId: self.Id, State: &GossipState{}}
	pid := actor.NewPID(other.Address(), DefaultGossipActorName)
	r, err := c.ActorSystem.Root.RequestFuture(pid, request, 10*time.Second).Result()
	require.NoError(t, err)
	require.True(t, r.(*gossip.GossipResponse).Rejected)
	t.Log("dotnet rejected before discovery")
	// Send pending state once before publishing membership to the .NET provider.
	c.Gossip.SendState()
	_, err = fmt.Fprintf(in, "%s %s %d\n", self.Id, self.Host, self.Port)
	require.NoError(t, err)
	joined := get("JOINED")
	require.Equal(t, fmt.Sprint(c.MemberList.Members().TopologyHash()), joined[1])
	r, err = c.ActorSystem.Root.RequestFuture(pid, request, 10*time.Second).Result()
	require.NoError(t, err)
	require.False(t, r.(*gossip.GossipResponse).Rejected)
	t.Log("dotnet accepted after discovery")
	require.Equal(t, self.Id, get("PASS")[1])
	require.Eventually(t, func() bool {
		state, err := c.Gossip.GetState("interop.net")
		heartbeats, heartbeatErr := c.Gossip.GetState(HeartbeatKey)
		hash, ok := c.MemberList.TopologyConsensus(ctx)
		val := new(wrapperspb.StringValue)
		return err == nil && heartbeatErr == nil && ok && hash == c.MemberList.Members().TopologyHash() && heartbeats[other.Id].GetSequenceNumber() > 0 && state[other.Id] != nil && state[other.Id].Value.UnmarshalTo(val) == nil && val.Value == "from-dotnet"
	}, 15*time.Second, 100*time.Millisecond)
	t.Log("received dotnet data, heartbeat and matching topology consensus")
	received := make(chan struct{}, 1)
	sub := c.ActorSystem.EventStream.Subscribe(func(event any) {
		if msg, ok := event.(*ActivationTerminated); ok && msg.GetPid().GetId() == "broadcast-from-dotnet" {
			received <- struct{}{}
		}
	})
	defer c.ActorSystem.EventStream.Unsubscribe(sub)
	name, _ := c.Gossip.peerActors.Load(other.Id)
	require.Equal(t, DefaultGossipActorName, name)
	c.MemberList.BroadcastEvent(&ActivationTerminated{Pid: actor.NewPID(self.Address(), "broadcast-from-go"), ClusterIdentity: NewClusterIdentity("interop", "test")}, false)
	get("BROADCAST")
	select {
	case <-received:
		t.Log("bidirectional event broadcast passed")
	case <-time.After(5 * time.Second):
		t.Fatal("missing .NET broadcast")
	}
	_, err = fmt.Fprintln(in, "stop")
	require.NoError(t, err)
	for scanner.Scan() {
		t.Log(scanner.Text())
	}
	require.NoError(t, scanner.Err())
	require.NoError(t, cmd.Wait())
	left, err := c.Gossip.GetState(GracefullyLeftKey)
	require.NoError(t, err)
	require.True(t, left[other.Id] != nil || c.Remote.BlockList().IsBlocked(other.Id))
	t.Log("dotnet sent graceful departure")
}
