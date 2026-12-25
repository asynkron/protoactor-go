//go:build dotnet

package disthash

import (
	"bufio"
	"context"
	"fmt"
	"io"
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
	fixture := startDotNetFixture(t, "requests")
	stdin := fixture.stdin
	peer := fixture.member(t, "dotnet-echo")

	member, self := startGoInteropMember(t, true)
	member.MemberList.UpdateClusterTopology(cluster.Members{self, peer})
	_, err := fmt.Fprintf(stdin, "%s %s %d\n", self.Id, self.Host, self.Port)
	require.NoError(t, err)
	fixture.readStatus(t, "JOINED")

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
	fixture.readStatus(t, "PASS")
	fixture.stop(t)
}

func (f *dotNetFixture) stop(t *testing.T) {
	t.Helper()
	_, err := fmt.Fprintln(f.stdin, "stop")
	require.NoError(t, err)
	for f.scanner.Scan() {
		t.Logf("dotnet: %s", f.scanner.Text())
	}
	require.NoError(t, f.scanner.Err())
	require.NoError(t, f.cmd.Wait())
}

type dotNetFixture struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	scanner *bufio.Scanner
}

func startDotNetFixture(t *testing.T, mode string) *dotNetFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	cmd := exec.CommandContext(ctx, "dotnet", "../../testdata/gossip-dotnet/bin/Release/net8.0/GossipInterop.dll", mode)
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

	fixture := &dotNetFixture{cmd: cmd, stdin: stdin, scanner: bufio.NewScanner(stdout)}
	return fixture
}

func (f *dotNetFixture) readStatus(t *testing.T, status string) []string {
	t.Helper()
	for f.scanner.Scan() {
		line := f.scanner.Text()
		t.Logf("dotnet: %s", line)
		if strings.HasPrefix(line, status+" ") {
			return strings.Fields(line)
		}
	}
	t.Fatalf("no %s from dotnet: %v", status, f.scanner.Err())
	return nil
}

func (f *dotNetFixture) member(t *testing.T, kind string) *cluster.Member {
	t.Helper()
	ready := f.readStatus(t, "READY")
	require.Len(t, ready, 3)
	host, portText, err := net.SplitHostPort(ready[2])
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	member := &cluster.Member{Id: ready[1], Host: host, Port: int32(port)}

	if kind != "" {
		member.Kinds = []string{kind}
	}
	return member
}

func startGoInteropMember(t *testing.T, hostEcho bool) (*cluster.Cluster, *cluster.Member) {
	t.Helper()
	system := actor.NewActorSystem()
	echo := actor.PropsFromFunc(func(ctx actor.Context) {
		if payload, ok := ctx.Message().(*actor.PID); ok {
			ctx.Respond(actor.NewPID(ctx.ActorSystem().Address(), "go/"+payload.Id+"/"+ctx.MessageHeader().Get("interop")))
		}
	})
	var options []cluster.ConfigOption
	if hostEcho {
		options = append(options, cluster.WithKinds(cluster.NewKind("go-echo", echo)))
	}
	config := cluster.Configure("interop", test.NewTestProvider(test.NewInMemAgent()), NewDotNetCompatible(),
		remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000")), options...)
	member := cluster.New(system, config)
	member.StartMember()
	t.Cleanup(func() { member.Shutdown(false) })

	host, localPort, err := system.GetHostPort()
	require.NoError(t, err)
	self := &cluster.Member{Id: system.ID, Host: host, Port: int32(localPort), Kinds: member.GetClusterKinds()}

	return member, self
}

// TestDotNetClusterFailover verifies requests to the same identity after its host goes down.
func TestDotNetClusterFailover(t *testing.T) {
	const identity = "failover-target"
	t.Run("Go to .NET", func(t *testing.T) {
		caller, self := startGoInteropMember(t, false)
		first := startDotNetFixture(t, "failover-host")
		second := startDotNetFixture(t, "failover-host")
		firstHost, secondHost := first.member(t, "dotnet-echo"), second.member(t, "dotnet-echo")
		first.topology(t, self, secondHost)
		second.topology(t, self, firstHost)
		caller.MemberList.UpdateClusterTopology(cluster.Members{self, firstHost, secondHost})

		request := func(payload, header string) string {
			envelope := &actor.MessageEnvelope{Message: actor.NewPID(self.Address(), payload)}
			envelope.SetHeader("interop", header)
			reply, err := caller.Request(identity, "dotnet-echo", envelope, cluster.WithTimeout(3*time.Second))
			require.NoError(t, err)
			pid, ok := reply.(*actor.PID)
			require.True(t, ok, "unexpected reply %T", reply)
			require.Equal(t, "dotnet/"+payload+"/"+header, pid.Id)
			return pid.Address
		}

		address := request("before", "first-header")
		require.Contains(t, []string{firstHost.Address(), secondHost.Address()}, address)
		if address == secondHost.Address() {
			first, second = second, first
			secondHost = firstHost
		}
		require.NoError(t, first.cmd.Process.Kill())
		require.Error(t, first.cmd.Wait())
		second.topology(t, self)
		caller.MemberList.UpdateClusterTopology(cluster.Members{self, secondHost})
		require.Equal(t, secondHost.Address(), request("after", "second-header"))
		second.stop(t)
	})

	t.Run(".NET to Go", func(t *testing.T) {
		caller := startDotNetFixture(t, "failover-caller")
		self := caller.member(t, "")
		first, firstHost := startGoInteropMember(t, true)
		second, secondHost := startGoInteropMember(t, true)
		topology := cluster.Members{self, firstHost, secondHost}
		first.MemberList.UpdateClusterTopology(topology)
		second.MemberList.UpdateClusterTopology(topology)
		caller.topology(t, firstHost, secondHost)

		request := func(payload, header string) string {
			_, err := fmt.Fprintln(caller.stdin, "request", identity, payload, header)
			require.NoError(t, err)
			reply := caller.readStatus(t, "REPLY")
			require.Len(t, reply, 3)
			require.Equal(t, "go/"+payload+"/"+header, reply[2])
			return reply[1]
		}

		address := request("before", "first-header")
		require.Contains(t, []string{firstHost.Address(), secondHost.Address()}, address)
		if address == secondHost.Address() {
			first, second = second, first
			secondHost = firstHost
		}
		first.Shutdown(false)
		second.MemberList.UpdateClusterTopology(cluster.Members{self, secondHost})
		caller.topology(t, secondHost)
		require.Equal(t, secondHost.Address(), request("after", "second-header"))
		caller.stop(t)
	})
}

func (f *dotNetFixture) topology(t *testing.T, peers ...*cluster.Member) {
	t.Helper()
	fields := []string{"topology"}
	for _, peer := range peers {
		kinds := strings.Join(peer.Kinds, ",")
		if kinds == "" {
			kinds = "-"
		}
		fields = append(fields, peer.Id, peer.Host, strconv.Itoa(int(peer.Port)), kinds)
	}
	_, err := fmt.Fprintln(f.stdin, strings.Join(fields, " "))
	require.NoError(t, err)
	f.readStatus(t, "JOINED")
}
