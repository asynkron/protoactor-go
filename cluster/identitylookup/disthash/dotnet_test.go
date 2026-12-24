//go:build dotnet

package disthash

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
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/cluster/clusterproviders/test"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
)

// TestDotNetClusterRequests exercises remote activation and request/reply in both directions.
func TestDotNetClusterRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	cmd := exec.CommandContext(ctx, "dotnet", "../../testdata/gossip-dotnet/bin/Release/net8.0/GossipInterop.dll", "requests")
	t.Cleanup(func() {
		cancel()
		if cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	cmd.Stderr = os.Stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = stdin.Close() })

	scanner := bufio.NewScanner(stdout)
	readStatus := func(status string) []string {
		t.Helper()
		for scanner.Scan() {
			line := scanner.Text()
			t.Logf("dotnet: %s", line)
			if strings.HasPrefix(line, status+" ") {
				return strings.Fields(line)
			}
		}
		t.Fatalf("no %s from dotnet: %v", status, scanner.Err())
		return nil
	}
	ready := readStatus("READY")
	require.Len(t, ready, 3)
	host, portText, err := net.SplitHostPort(ready[2])
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	peer := &cluster.Member{Id: ready[1], Host: host, Port: int32(port), Kinds: []string{"dotnet-echo"}}

	system := actor.NewActorSystem()
	echo := actor.PropsFromFunc(func(ctx actor.Context) {
		if payload, ok := ctx.Message().(*actor.PID); ok {
			ctx.Respond(actor.NewPID(ctx.ActorSystem().Address(), "go/"+payload.Id+"/"+ctx.MessageHeader().Get("interop")))
		}
	})
	config := cluster.Configure("interop", test.NewTestProvider(test.NewInMemAgent()), NewDotNetCompatible(),
		remote.Configure("127.0.0.1", 0), cluster.WithKinds(cluster.NewKind("go-echo", echo)))
	member := cluster.New(system, config)
	member.StartMember()
	t.Cleanup(func() { member.Shutdown(false) })

	host, localPort, err := system.GetHostPort()
	require.NoError(t, err)
	self := &cluster.Member{Id: system.ID, Host: host, Port: int32(localPort), Kinds: member.GetClusterKinds()}
	member.MemberList.UpdateClusterTopology(cluster.Members{self, peer})
	_, err = fmt.Fprintf(stdin, "%s %s %d\n", self.Id, self.Host, self.Port)
	require.NoError(t, err)
	readStatus("JOINED")

	request := &actor.MessageEnvelope{Message: actor.NewPID(self.Address(), "from-go")}
	request.SetHeader("interop", "go-header")
	reply, err := member.Request("dotnet-target", "dotnet-echo", request)
	require.NoError(t, err)
	pid, ok := reply.(*actor.PID)
	require.True(t, ok, "unexpected reply %T", reply)
	require.Equal(t, peer.Address(), pid.Address)
	require.Equal(t, "dotnet/from-go/go-header", pid.Id)

	_, err = fmt.Fprintln(stdin, "request")
	require.NoError(t, err)
	readStatus("PASS")
	_, err = fmt.Fprintln(stdin, "stop")
	require.NoError(t, err)
	for scanner.Scan() {
		t.Logf("dotnet: %s", scanner.Text())
	}
	require.NoError(t, scanner.Err())
	require.NoError(t, cmd.Wait())
}
