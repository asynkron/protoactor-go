# Go and .NET gossip integration test

The test starts a .NET cluster member on loopback. A Go peer sends a request
before discovery and retries after the provider publishes both members.
Both peers check the other's application data, heartbeat and topology hash.
The test also exchanges activation termination events in both directions
and checks that Go observes the .NET member's graceful departure.

Use the .NET 8 SDK or later, the .NET 8 runtime and a checkout of
[protoactor-dotnet at 6a570628](https://github.com/asynkron/protoactor-dotnet/tree/6a5706283022e865f0e490e85ec7a7c5f4f891e0).
Run these commands from the Go repository root, substituting the absolute
path to that checkout.

```sh
dotnet build cluster/testdata/gossip-dotnet/GossipInterop.csproj -c Release -p:TargetFrameworks=net8.0 -p:ProtoActorDotNetRoot=/absolute/path/to/protoactor-dotnet
go test -tags=dotnet ./cluster -run '^TestDotNetLoopback$' -count=1 -v
```

The untagged Go tests use fixed wire messages and hash values from the same
revision and run without .NET. Canonical `make quality` additionally builds this
fixture in an owned temporary directory against the exact pin above and runs
the real tagged scenarios. It requires Git, source/NuGet download access, a
.NET 8 or later SDK and the .NET 8 runtime. Missing prerequisites or failed,
skipped or missing scenarios fail quality. `PROTOACTOR_DOTNET_FIXTURE` selects
the temporary assembly; manual runs can keep the default local build path.

The cluster fixture supplies the public test-only remoting token on outbound streams so
the authenticated Go peer admits its traffic. It binds only to loopback; the
fixture's .NET listener does not implement production admission. See the
[cluster security and migration guide](../../../docs/security/cluster-remoting.md)
before connecting an external runtime in a deployment. The pinned runtime's
[RemoteConfig.CallOptions](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Remote/RemoteConfig.cs)
provides the outbound gRPC metadata hook. This fixture migration has no separate
cross-runtime acceptance receipt in the ordinary Go quality gate.

## Direct remoting

Canonical `make quality` / `.\make.cmd quality` additionally builds this fixture
against the exact .NET revision above in an owned temporary checkout and runs
`remote.TestDotNetRemoting`. Its `remoting` mode starts only Proto.Remote,
without a cluster or identity lookup. It checks request/reply in both directions,
nonzero and zero request IDs, sender address restoration and senderless delivery
with and without headers. Missing prerequisites or skipped execution fail quality.
See [the revision-pinned comparison and runtime requirements](../../../docs/remoting-dotnet.md).

The canonical build uses `-p:RemotingOnly=true` to reference Proto.Remote directly;
ordinary builds retain the cluster modes and Proto.Cluster dependency.

For standalone verifier execution after the build command above, set
`PROTOACTOR_DOTNET_INTEROP_DLL` to the absolute path of
`cluster/testdata/gossip-dotnet/bin/Release/net8.0/GossipInterop.dll`, then run:

```sh
go test -tags=dotnet ./remote -run '^TestDotNetRemoting$' -count=1 -v
```

Managed task agents request native quality; they do not execute this command.
Go-only fixed-message tests do not establish a live cross-runtime pass.

## Cluster requests

The same fixture also exercises a cold cluster activation followed by a
request/reply in each direction. Each peer hosts its own kind, and the reply
echoes the payload and the header observed by the receiving actor.

```sh
go test -tags=dotnet ./cluster/identitylookup/disthash -run '^TestDotNetClusterRequests$' -count=1 -v
```

The test uses `disthash.NewDotNetCompatible()` on Go and
`PartitionActivatorLookup` on .NET. Both use the same partition activator
actor name and placement algorithm. This request test uses one host per kind.

## Cluster request recovery

The failover test gives the requested kind two hosts on the same runtime.
After the first request identifies the active host, the test stops that host
and publishes the resulting topology to the survivors. The same caller
requests the same identity and checks the surviving host's address, echoed
payload and header. It runs with both Go and .NET as the caller.

The fixture supplies topology changes explicitly. This test covers activation
recovery after a member is removed from topology.

```sh
go test -tags=dotnet ./cluster/identitylookup/disthash -run '^TestDotNetClusterFailover$' -count=1 -v
```
