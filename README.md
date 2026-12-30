[![Go Report Card](https://goreportcard.com/badge/github.com/asynkron/protoactor-go)](https://goreportcard.com/report/github.com/asynkron/protoactor-go)
[![GoDoc](https://godoc.org/github.com/asynkron/protoactor-go?status.svg)](https://godoc.org/github.com/asynkron/protoactor-go)
[![checks](https://github.com/asynkron/protoactor-go/actions/workflows/checks.yml/badge.svg)](https://github.com/asynkron/protoactor-go/actions/workflows/checks.yml)
[![Sourcegraph](https://sourcegraph.com/github.com/asynkron/protoactor-go/-/badge.svg)](https://sourcegraph.com/github.com/asynkron/protoactor-go?badge)

### [Join our Slack channel](https://join.slack.com/t/asynkron/shared_invite/zt-ko824601-yGN1d3GHF9jzZX2VtONodQ)

# Cross platform actors

Introducing cross platform actor support between Go and C#.

Can I use this?
The Go implementation is still in beta, there are users using Proto Actor for Go in production already.
But be aware that the API might change over time until 1.0.

## Sourcecode - Go

This is the Go repository for Proto Actor.

See the [project roadmap](ROADMAP.md) for the current Now and Next priorities.

The C# implementation can be found
here [https://github.com/asynkron/protoactor-dotnet](https://github.com/asynkron/protoactor-dotnet)

Cluster members and clients require remoting authentication. See the
[configuration, transport security and migration guide](docs/security/cluster-remoting.md)
before upgrading or running cluster examples.

## Design principles:

**Minimalistic API** -
The API should be small and easy to use.
Avoid enterprisey JVM like containers and configurations.

**Build on existing technologies** - There are already a lot of great tech for e.g. networking and clustering, build on
those.
e.g. gRPC streams for networking, Consul.IO for clustering.

**Pass data, not objects** - Serialization is an explicit concern, don't try to hide it.
Protobuf all the way.

**Be fast** - Do not trade performance for magic API trickery.

Ultra fast remoting, Proto Actor currently manages to pass over **two million messages per second** between nodes using
only two actors, while still preserving message order!
This is six times more the new super advanced UDP based Artery transport for Scala Akka, and 30 times faster than
Akka.NET.

```text
:> node1.exe
Started EndpointManager
Started Activator
Starting Proto.Actor server address="127.0.0.1:8081"
Started EndpointWatcher address="127.0.0.1:8080"
Started EndpointWriter address="127.0.0.1:8080"
EndpointWriter connecting address="127.0.0.1:8080"
EndpointWriter connected address="127.0.0.1:8080"
2020/06/22 10:45:20 Starting to send
2020/06/22 10:45:20 50000
2020/06/22 10:45:20 100000
2020/06/22 10:45:20 150000
... snip ...
2020/06/22 10:45:21 900000
2020/06/22 10:45:21 950000
2020/06/22 10:45:21 1000000
2020/06/22 10:45:21 Elapsed 732.9921ms
2020/06/22 10:45:21 Msg per sec 2728542 <--

```

## History

As the creator of the Akka.NET project, I have come to some distinct conclusions while being involved in that project.
In Akka.NET we created our own thread pool, our own networking layer, our own serialization support, our own
configuration support etc. etc.
This was all fun and challenging, it is however now my firm opinion that this is the wrong way to go about things.

**If possible, software should be composed, not built**, only add code to glue existing pieces together.
This yields a much better time to market, and allows us to focus on solving the actual problem at hand, in this case
concurrency and distributed programming.

Proto Actor builds on existing technologies, Protobuf for serialization, gRPC streams for network transport.
This ensures cross platform compatibility, network protocol version tolerance and battle proven stability.

Another extremely important factor here is business agility and having an exit strategy.
By being cross platform, your organization is no longer tied into a specific platform, if you are migrating from .NET to
Go,
This can be done while still allowing actor based services to communicate between platforms.

Reinvent by not reinventing.

---

## Why Actors

![batman](/resources/batman.jpg)

- Decoupled Concurrency
- Distributed by default
- Fault tolerance

For a more indepth description of the differences, see this
thread [Actors vs. CSP](https://www.quora.com/Go-programming-language-How-are-Akka-actors-are-different-than-Goroutines-and-Channels)

## Building

Install Go 1.26.0 or later, as required by [go.mod](go.mod), and Git. Clone the
repository into a directory of your choice and build the Go module:

```sh
git clone https://github.com/asynkron/protoactor-go.git
cd protoactor-go
go build ./...
```

Go downloads the module dependencies as needed. The checkout does not need to be
under `$GOPATH`. These commands also work on Windows without Make or Cygwin.

The default `make` target runs the same `go build ./...` command and uses the
checked-in generated protobuf code. Protobuf regeneration is a separate `make proto`
step that invokes [buildall.sh](buildall.sh). It requires Bash, `protoc`, and the Go
generator tooling used by the individual build scripts. It also runs
[modtidy.sh](modtidy.sh) across the repository's modules, so it can change module
dependency files as well as generated code.

## Testing

Run `make quality` from the repository root, or `.\make.cmd quality` on Windows.
Install Go as required by [go.mod](go.mod), Git, a net8.0-capable .NET SDK, and
the .NET 8 and ASP.NET Core runtimes. Allow source, Go module, tool, and NuGet
downloads, including access to GitHub. The verifier host must support Go race
execution and executing 386 binaries; cross-compilation alone is insufficient.
Ready dedicated local integration services, or a running Linux Docker engine
with Compose v2 supporting `up --wait`, are also required. The canonical runner:

- Runs the same revive v1.15.0 lint check as `make lint`, with its existing default warning policy.
- Checks grain artifact regeneration in an isolated temporary directory using
  pinned generator tooling.
- Borrows ready dedicated local Consul, etcd, and ZooKeeper test services at their
  default endpoints and leaves them running.
- Starts missing services in an isolated Compose project using dynamically
  allocated loopback host ports, and automatically removes its containers and
  volumes after tests or a startup failure.
- Checks service readiness, including a nonempty Consul leader at
  `/v1/status/leader` on the selected Consul endpoint.
- Runs uncached full tests and vet for every package in the root Go module, including
  provider integration tests, with no `-short` filter.
- Runs race checks, executes actor supervision regressions as 386 binaries, and
  runs short tests with vet in the three selected nested benchmark modules.
- Runs Go/.NET direct remoting and cluster acceptance, followed by actor workload
  smoke, profile, and telemetry acceptance.

The Compose file supplies Consul 1.21.4 in dev mode and service health checks.
Borrowed services must be dedicated to testing and contain no production data.
The documented standalone Consul prerequisite is `consul agent -dev`; its leader
endpoint must return a nonempty JSON string. Canonical quality checks readiness
for both borrowed and runner-owned services. See the
[canonical quality guide](internal/quality/README.md) for tool and host prerequisites,
all gate phases, default endpoints, service ownership, and startup diagnostics.

Example modules with their own `go.mod` remain outside the root module's `./...`
scope; quality explicitly includes the actor-inprocess-benchmark,
actor-spawn-benchmark, and remote-benchmark modules. Other example modules remain
separate. Kubernetes integration tests retain their existing environment-based
skips when no cluster is configured.

Faktorial uses `make worktree` to download dependencies in the assigned checkout.
It runs the same Go quality command from [the verification manifest](.faktorial/main-verify.json).
When `FAKTORIAL_QUALITY_EVIDENCE_DIR` is set, the runner writes `go-tests.quality-evidence.json`
there with test counts, durations and failed test identities. A failed test, lint
invocation, service startup, or Consul readiness check returns a nonzero exit code.
Incomplete setup or lint execution cannot produce complete passing test evidence.

`make lint` runs just revive and does not start services. It reports existing lint
warnings without turning them into errors, matching the prior lint target.

## Hello world

The [Hello World example](examples/actor-helloworld/main.go) creates an actor system,
spawns an actor, and sends it a greeting message.

With Go installed, run these commands from the repository root:

```sh
cd examples/actor-helloworld
go run .
```

The example logs a Hello greeting with `who=Roger` and waits for Enter to exit.
It has its own Go module, which uses the Proto.Actor source in this checkout.

<a id="state-machines--setbehavior-pushbehavior-and-popbehavior"></a>

## State machines / Behavior switching

Use `actor.Behavior` to dispatch messages to the current receive function. Initialize
it with `actor.NewBehavior()`, select the initial handler with `Become`, and forward
messages from the actor's `Receive` method to `Behavior.Receive`.

`Become` replaces the entire handler stack. To preserve earlier handlers, use
`BecomeStacked` to push a handler and `UnbecomeStacked` to remove the top handler
and return to the previous one.

The [behavior-switch example](examples/actor-setbehavior/main.go) initializes its
`One` handler, creates an actor system, and spawns the actor with
`pid := rootContext.Spawn(props)`, where `rootContext` is `system.Root`.
The first greeting prints `Hello Roger` and switches to `Other` using `Become`.
The second greeting is handled by `Other`, which prints
`Roger, ey we are now handling messages in another behavior`.

With Go installed, run these commands from the repository root:

```sh
cd examples/actor-setbehavior
go run .
```

This example has its own Go module, which uses the Proto.Actor source in this
checkout. Wait for both greetings, then press Enter to exit.

## Lifecycle events

Proto Actor delivers lifecycle events as messages to the actor's `Receive` method.

The [lifecycle example](examples/actor-lifecycleevents/main.go) handles
`Started`, `Stopping`, `Stopped`, and `Restarting` messages alongside a greeting.
It creates an actor system with `actor.NewActorSystem()` and spawns the actor with
`pid := system.Root.Spawn(props)`.

With Go installed, run these commands from the repository root:

```sh
cd examples/actor-lifecycleevents
go run .
```

This example has its own Go module, which uses the Proto.Actor source in this
checkout. It sends a Hello greeting with `Who=Roger`, pauses for one second, and
requests that the actor stop. The actor logs its greeting and lifecycle messages;
an ordinary run exercises `Started`, `Stopping`, and `Stopped`, but does not
trigger `Restarting`. The pause is illustrative, not synchronization: it does
not guarantee that the greeting is processed before the stop request. Wait for
the lifecycle logs, then press Enter to exit.

## Supervision

Root actors are supervised by the `actor.DefaultSupervisionStrategy()`, which always issues a `actor.RestartDirective`
for failing actors
Child actors are supervised by their parents.
Parents can customize their child supervisor strategy using `Proto Actor.Props`

### Example

```go
type Hello struct{ Who string }
type ParentActor struct{}

func (state *ParentActor) Receive(context actor.Context) {
    switch msg := context.Message().(type) {
    case Hello:
        props := actor.PropsFromProducer(NewChildActor)
        child := context.Spawn(props)
        context.Send(child, msg)
    }
}

func NewParentActor() actor.Actor {
    return &ParentActor{}
}

type ChildActor struct{}

func (state *ChildActor) Receive(context actor.Context) {
    switch msg := context.Message().(type) {
    case *actor.Started:
        fmt.Println("Starting, initialize actor here")
    case *actor.Stopping:
        fmt.Println("Stopping, actor is about shut down")
    case *actor.Stopped:
        fmt.Println("Stopped, actor and its children are stopped")
    case *actor.Restarting:
        fmt.Println("Restarting, actor is about restart")
    case Hello:
        fmt.Printf("Hello %v\n", msg.Who)
        panic("Ouch")
    }
}

func NewChildActor() actor.Actor {
    return &ChildActor{}
}

func main() {
	decider := func(reason interface{}) actor.Directive {
		log.Printf("handling failure for child. reason:%v", reason)

		// return actor.StopDirective
		return actor.RestartDirective
	}
	supervisor := actor.NewOneForOneStrategy(10, 1000, decider)

	ctx := actor.NewActorSystem().Root
	props := actor.PropsFromProducer(NewParentActor).WithSupervisor(supervisor)

	pid := ctx.Spawn(props)
	ctx.Send(pid, Hello{Who: "Roger"})

	console.ReadLine()
}
```

## Networking / Remoting

Proto Actor uses gRPC for remoting and Protocol Buffers for message serialization.
The [remote-header example](examples/remote-header) demonstrates a two-node ping/pong
exchange with a message header. Both nodes create an actor system and start its
remoting extension with `remote.NewRemote(system, cfg)` and `r.Start()`. See
[node1](examples/remote-header/node1/main.go),
[node2](examples/remote-header/node2/main.go), and the
[message contracts](examples/remote-header/messages/protos.proto) for the complete source.

Use Go 1.26.0 or later, as required by the
[example module](examples/remote-header/go.mod), and keep loopback ports 8080 and
8081 free. The example has its own Go module; its `replace` directive uses the
Proto.Actor source in this checkout.

In the first terminal, start node2 from the repository root:

```sh
cd examples/remote-header
go run ./node2
```

Node2 listens on `127.0.0.1:8080` and spawns the actor named `remote`. Wait for
its server startup log before starting node1. In a second terminal, also starting
from the repository root:

```sh
cd examples/remote-header
go run ./node1
```

Node1 listens on `127.0.0.1:8081`, sends its actor PID to node2 in a
`StartRemote` request, then sends a `Ping`. Node2 replies with a `Pong` carrying
`test_header=header_from_node2`. Node1 logs
`Receive pong message with header:header_from_node2`. Wait for that message, then
press Enter in each terminal to exit.

This is standalone remoting on trusted loopback, using the default plaintext
transport without authentication. Cluster members and clients require remoting
authentication; see the [cluster remoting security guide](docs/security/cluster-remoting.md)
for authentication, transport security, and trust requirements.

For more examples, see the [examples directory](examples).

## Contributors

<a href="https://github.com/asynkron/protoactor-go/graphs/contributors">
  <img src="https://contributors-img.web.app/image?repo=asynkron/protoactor-go" />
</a>

Made with [contributors-img](https://contributors-img.web.app). 
