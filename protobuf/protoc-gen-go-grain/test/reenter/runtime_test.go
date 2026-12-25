package hello_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	hello "github.com/asynkron/protoactor-go/protobuf/protoc-gen-go-grain/test/reenter"
	"github.com/asynkron/protoactor-go/remote"
	"github.com/stretchr/testify/require"
)

// Deadlines bound a hung harness; no assertion measures product latency.
const harnessTimeout = 10 * time.Second

type greeting struct {
	prefix string
	worker *actor.PID
}

func (*greeting) Init(cluster.GrainContext)           {}
func (*greeting) Terminate(cluster.GrainContext)      {}
func (*greeting) ReceiveDefault(cluster.GrainContext) {}

func (g *greeting) Dowork(request *hello.DoworkRequest, ctx cluster.GrainContext) (*hello.DoworkResponse, error) {
	if request.Name == "error" {
		return nil, grainFailure()
	}
	return &hello.DoworkResponse{Message: fmt.Sprintf("%s/%s/%s:%s", ctx.Kind(), ctx.Identity(), g.prefix, request.Name)}, nil
}

func (g *greeting) SayHello(request *hello.SayHelloRequest, respond func(*hello.SayHelloResponse), onError func(error), ctx cluster.GrainContext) error {
	if request.Name == "immediate-error" {
		return grainFailure()
	}
	future := ctx.RequestFuture(g.worker, request.Name, harnessTimeout)
	ctx.ReenterAfter(future, func(result interface{}, err error) {
		if err != nil {
			onError(err)
		} else if request.Name == "deferred-error" {
			onError(grainFailure())
		} else {
			respond(&hello.SayHelloResponse{Message: result.(string)})
		}
	})
	return nil
}

func grainFailure() error {
	return fmt.Errorf("service: %w", cluster.NewGrainErrorResponse(cluster.ErrorReason_FAILED_PRECONDITION, "cannot greet").
		WithMetadata(map[string]string{"operation": "greeting"}))
}

func assertGrainFailure(t *testing.T, err error) {
	t.Helper()
	var response *cluster.GrainErrorResponse
	require.True(t, errors.As(err, &response), "expected caller-visible grain error, got %v", err)
	require.Equal(t, cluster.ErrorReason_FAILED_PRECONDITION, response.Reason)
	require.Equal(t, "cannot greet", response.Message)
	require.Equal(t, map[string]string{"operation": "greeting"}, response.Metadata)
}

func newCluster(t *testing.T) *cluster.Cluster {
	t.Helper()
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	// Use the real cluster request context and PID cache with valid admission
	// configuration, without starting membership services or a remoting listener.
	remoteConfig := remote.Configure("127.0.0.1", 0, remote.WithAuthentication("test-only-cluster-secret-000000000000"))
	return cluster.New(system, cluster.Configure("generated", nil, nil, remoteConfig,
		cluster.WithRequestTimeout(harnessTimeout)))
}

func activate(t *testing.T, c *cluster.Cluster, kind *cluster.Kind, identity string) *actor.PID {
	t.Helper()
	props := cluster.WithClusterIdentity(kind.Props, cluster.NewClusterIdentity(identity, kind.Kind))
	pid := c.ActorSystem.Root.Spawn(props)
	c.PidCache.Set(identity, kind.Kind, pid)
	t.Cleanup(func() { require.NoError(t, c.ActorSystem.Root.StopFuture(pid).Wait()) })
	return pid
}

func TestKindFactoriesRemainIndependent(t *testing.T) {
	c := newCluster(t)
	hello.HelloFactory(func() hello.Hello { return &greeting{prefix: "legacy"} })
	t.Cleanup(func() { hello.HelloFactory(nil) })
	first := hello.NewHelloKind(func() hello.Hello { return &greeting{prefix: "first"} }, 0)
	second := hello.NewHelloKind(func() hello.Hello { return &greeting{prefix: "second"} }, 0)
	legacy := hello.GetHelloKind()
	// Registration changes before activation must not replace either NewKind's factory.
	hello.HelloFactory(func() hello.Hello { return &greeting{prefix: "registered"} })
	for _, test := range []struct {
		identity string
		kind     *cluster.Kind
		prefix   string
	}{
		{"first", first, "first"},
		{"second", second, "second"},
		{"legacy", legacy, "registered"},
		{"first-again", first, "first"},
	} {
		activate(t, c, test.kind, test.identity)
		client := hello.GetHelloGrainClient(c, test.identity)
		response, err := client.Dowork(&hello.DoworkRequest{Name: "work"})
		require.NoError(t, err)
		require.Equal(t, "Hello/"+test.identity+"/"+test.prefix+":work", response.Message)
	}
}

func TestGeneratedCallerErrors(t *testing.T) {
	c := newCluster(t)
	activate(t, c, hello.NewHelloKind(func() hello.Hello { return &greeting{} }, 0), "errors")
	client := hello.GetHelloGrainClient(c, "errors")
	_, err := client.Dowork(&hello.DoworkRequest{Name: "error"})
	assertGrainFailure(t, err)
	_, err = client.SayHello(&hello.SayHelloRequest{Name: "immediate-error"})
	assertGrainFailure(t, err)
	for _, test := range []struct {
		name    string
		request *cluster.GrainRequest
		reason  string
	}{
		{"unknown-positive", &cluster.GrainRequest{MethodIndex: 99}, cluster.ErrorReason_UNIMPLEMENTED},
		{"unknown-negative", &cluster.GrainRequest{MethodIndex: -1}, cluster.ErrorReason_UNIMPLEMENTED},
		{"invalid-payload", &cluster.GrainRequest{MethodIndex: 1, MessageData: []byte{0xff}}, cluster.ErrorReason_INVALID_ARGUMENT},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := c.Request("errors", "Hello", test.request)
			require.NoError(t, err)
			response, ok := result.(*cluster.GrainErrorResponse)
			require.True(t, ok, "expected grain error reply, got %T", result)
			require.Equal(t, test.reason, response.Reason)
			require.NotEmpty(t, response.Message)
			if test.reason == cluster.ErrorReason_UNIMPLEMENTED {
				require.Contains(t, response.Message, fmt.Sprint(test.request.MethodIndex))
			}
		})
	}
}

type release struct{}

func TestReentrantRepliesReturnToOriginalCaller(t *testing.T) {
	for _, name := range []string{"greeting", "deferred-error"} {
		t.Run(name, func(t *testing.T) {
			c := newCluster(t)
			ready := make(chan struct{})
			var sender *actor.PID
			var pending string
			worker := c.ActorSystem.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
				switch message := ctx.Message().(type) {
				case string:
					sender, pending = ctx.Sender(), message
					close(ready)
				case release:
					ctx.Send(sender, pending)
				}
			}))
			t.Cleanup(func() { require.NoError(t, c.ActorSystem.Root.StopFuture(worker).Wait()) })
			activate(t, c, hello.NewHelloKind(func() hello.Hello { return &greeting{worker: worker} }, 0), "reentrant")
			client := hello.GetHelloGrainClient(c, "reentrant")
			type outcome struct {
				response *hello.SayHelloResponse
				err      error
			}
			done := make(chan outcome, 1)
			go func() {
				response, err := client.SayHello(&hello.SayHelloRequest{Name: name})
				done <- outcome{response, err}
			}()
			select {
			case <-ready:
			case <-time.After(harnessTimeout):
				t.Fatal("grain did not reach its deferred operation")
			}
			// This second caller completes before releasing the first operation.
			// It proves mailbox progress and would expose a reply sent to the wrong future.
			future, err := client.DoworkFuture(&hello.DoworkRequest{Name: "interleaved"})
			require.NoError(t, err)
			interleaved, err := future.Result()
			require.NoError(t, err)
			require.Equal(t, "Hello/reentrant/:interleaved", interleaved.(*hello.DoworkResponse).Message)
			c.ActorSystem.Root.Send(worker, release{})
			select {
			case result := <-done:
				if name == "deferred-error" {
					assertGrainFailure(t, result.err)
				} else {
					require.NoError(t, result.err)
					require.Equal(t, name, result.response.Message)
				}
			case <-time.After(harnessTimeout):
				t.Fatal("original caller did not receive its continuation reply")
			}
		})
	}
}
