//go:build dotnet

package remote

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

type interopReply struct {
	requestID uint32
	payload   *actor.PID
}

type interopReplyReceiver struct{ replies chan interopReply }

// SendUserMessage observes the reply's actual destination and decoded payload.
func (p *interopReplyReceiver) SendUserMessage(target *actor.PID, message interface{}) {
	_, payload, _ := actor.UnwrapEnvelope(message)
	pid, _ := payload.(*actor.PID)
	p.replies <- interopReply{requestID: target.RequestId, payload: pid}
}

// SendSystemMessage is unused by this request/reply receiver.
func (*interopReplyReceiver) SendSystemMessage(*actor.PID, interface{}) {}

// Stop is unused by this request/reply receiver.
func (*interopReplyReceiver) Stop(*actor.PID) {}

// TestDotNetRemoting uses real Proto.Remote endpoints without cluster discovery.
func TestDotNetRemoting(t *testing.T) {
	dll := os.Getenv("PROTOACTOR_DOTNET_INTEROP_DLL")
	require.NotEmpty(t, dll, "canonical quality supplies the pinned .NET fixture; see docs/remoting-dotnet.md")
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "dotnet", dll, "remoting")
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	cmd.Stderr = os.Stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = stdin.Close()
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	scanner := bufio.NewScanner(stdout)
	readStatus := func(prefix string) []string {
		t.Helper()
		for scanner.Scan() {
			line := scanner.Text()
			t.Logf("dotnet: %s", line)
			if strings.HasPrefix(line, prefix+" ") {
				return strings.Fields(line)
			}
		}
		t.Fatalf("no %s from .NET: scanner=%v context=%v", prefix, scanner.Err(), ctx.Err())
		return nil
	}
	ready := readStatus("READY")
	require.Len(t, ready, 3)
	peerAddress := ready[1]
	target := actor.NewPID(peerAddress, ready[2])

	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	transport := NewRemote(system, Configure("127.0.0.1", 0))
	transport.Start()
	t.Cleanup(func() { transport.Shutdown(true) })

	// This process records the destination RequestId, which Go's ordinary
	// single-use future does not use to distinguish replies.
	receiver := &interopReplyReceiver{replies: make(chan interopReply, 8)}
	sender, added := system.ProcessRegistry.Add(receiver, "go-caller")
	require.True(t, added)
	t.Cleanup(func() { system.ProcessRegistry.Remove(sender) })
	for _, requestID := range []uint32{23, 0, 42} {
		envelope := &actor.MessageEnvelope{Message: actor.NewPID(system.Address(), "from-go")}
		envelope.SetHeader("interop", "go-header")
		system.Root.RequestWithCustomSender(target, envelope, &actor.PID{
			Address: sender.Address, Id: sender.Id, RequestId: requestID,
		})
	}
	seen := make(map[uint32]bool)
	for range 3 {
		select {
		case reply := <-receiver.replies:
			require.Contains(t, []uint32{23, 0, 42}, reply.requestID)
			require.False(t, seen[reply.requestID], "duplicate or cross-correlated reply")
			seen[reply.requestID] = true
			require.NotNil(t, reply.payload)
			require.Equal(t, system.Address(), reply.payload.Address)
			require.Equal(t, "dotnet/from-go/go-header", reply.payload.Id)
			require.Equal(t, reply.requestID, reply.payload.RequestId)
		case <-ctx.Done():
			t.Fatal("Go requests did not receive correlated .NET replies")
		}
	}

	// The actor reports observations to the test; no assertion runs in its
	// mailbox goroutine. Buffered channels and the harness context bound waits.
	type incoming struct {
		id, header string
		sender     *actor.PID
	}
	deliveries := make(chan incoming, 8)
	echo, err := system.Root.SpawnNamed(actor.PropsFromFunc(func(ctx actor.Context) {
		if payload, ok := ctx.Message().(*actor.PID); ok {
			// Plain senderless deliveries use the reader's unenveloped fast path.
			// Their absent header is valid and must still reach the assertions.
			header := ""
			if headers := ctx.MessageHeader(); headers != nil {
				header = headers.Get("interop")
			}
			deliveries <- incoming{payload.Id, header, ctx.Sender()}
			if ctx.Sender() != nil {
				ctx.Respond(actor.NewPID(ctx.Sender().Address, "go/"+payload.Id+"/"+header))
			}
		}
	}), "go-remoting")
	require.NoError(t, err)
	t.Cleanup(func() { _ = system.Root.StopFuture(echo).Wait() })
	_, err = fmt.Fprintln(stdin, system.Address(), echo.Id)
	require.NoError(t, err)
	system.Root.Send(target, actor.NewPID(system.Address(), "senderless"))
	envelope := &actor.MessageEnvelope{Message: actor.NewPID(system.Address(), "senderless-header")}
	envelope.SetHeader("interop", "go-header")
	system.Root.Send(target, envelope)
	require.Equal(t, []string{"PASS", "remoting"}, readStatus("PASS"))

	want := map[string]string{"first": "dotnet-header", "second": "dotnet-header", "senderless": "", "senderless-header": "dotnet-header"}
	for range 4 {
		select {
		case delivery := <-deliveries:
			require.Contains(t, want, delivery.id, "unexpected or duplicate delivery")
			require.Equal(t, want[delivery.id], delivery.header)
			if strings.HasPrefix(delivery.id, "senderless") {
				require.Nil(t, delivery.sender)
			} else {
				require.NotNil(t, delivery.sender)
				require.Equal(t, peerAddress, delivery.sender.Address, "restore compressed .NET sender address")
			}
			delete(want, delivery.id)
		case <-ctx.Done():
			t.Fatal("Go did not observe every .NET request and senderless delivery")
		}
	}
	_, err = fmt.Fprintln(stdin, "stop")
	require.NoError(t, err)
	// Drain stdout before Wait so a peer cannot be stranded on its log pipe.
	for scanner.Scan() {
		t.Logf("dotnet: %s", scanner.Text())
	}
	require.NoError(t, scanner.Err())
	require.NoError(t, cmd.Wait())
}
