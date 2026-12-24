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
dotnet build cluster/testdata/gossip-dotnet/GossipInterop.csproj -c Release -p:ProtoActorDotNetRoot=/absolute/path/to/protoactor-dotnet
go test -tags=dotnet ./cluster -run '^TestDotNetLoopback$' -count=1 -v
```

The default Go suite uses fixed wire messages and hash values from the same
revision. It runs without a .NET installation.

## Cluster requests

The same fixture also exercises a cold cluster activation followed by a
request/reply in each direction. Each peer hosts its own kind, and the reply
echoes the payload and the header observed by the receiving actor.

```sh
go test -tags=dotnet ./cluster/identitylookup/disthash -run '^TestDotNetClusterRequests$' -count=1 -v
```

The test uses `disthash.NewDotNetCompatible()` on Go and
`PartitionActivatorLookup` on .NET. Both use the same partition activator
actor name. Configure a single hosting member per kind for this setup.
Placement across multiple hosts of the same kind and activation recovery
after a member leaves are outside this test's scope.
