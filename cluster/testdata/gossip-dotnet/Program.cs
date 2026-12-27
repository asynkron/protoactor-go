#if REMOTING_ONLY
await RemotingInterop.RunAsync();
#else
using Google.Protobuf;
using Google.Protobuf.WellKnownTypes;
using Grpc.Core;
using Proto;
using Proto.Cluster;
using Proto.Cluster.Partition;
using Proto.Cluster.PartitionActivator;
using Proto.Cluster.Gossip;
using Proto.Remote;
using Proto.Remote.GrpcNet;

if (args is ["supervision"])
{
    SupervisionParity.Run();
    return;
}

if (args is ["remoting"])
{
    await RemotingInterop.RunAsync();
    return;
}

var requests = args is ["requests"];
var failover = args is ["failover-host"] or ["failover-caller"];
var hostsEcho = requests || args is ["failover-host"];
var provider = new StaticProvider(hostsEcho ? new[] { "dotnet-echo" } : Array.Empty<string>());
var config = ClusterConfig.Setup("interop", provider,
    requests || failover ? new PartitionActivatorLookup() : new PartitionIdentityLookup());
if (hostsEcho)
{
    config = config.WithClusterKind("dotnet-echo", Props.FromFunc(context =>
    {
        if (context.Message is PID payload)
            context.Respond(PID.FromAddress(context.System.Address,
                $"dotnet/{payload.Id}/{context.Headers.GetOrDefault("interop")}"));
        return Task.CompletedTask;
    }));
}
var system = new ActorSystem()
    .WithRemote(RemoteConfig.BindToLocalhost() with
    {
        // Public loopback-only fixture credential, shared with the Go tests.
        CallOptions = new CallOptions(headers: new Metadata
        {
            { "protoactor-remoting-token", "test-only-cluster-secret-000000000000" }
        })
    })
    .WithCluster(config);
var cluster = system.Cluster();
await cluster.StartMemberAsync();
try
{
    Console.WriteLine($"READY {system.Id} {system.Address}");
    if (failover)
    {
        await RunFailoverAsync(cluster, provider.Self);
        return;
    }
    var fields = (await Console.In.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(45)))!.Split(' ');
    var peer = new Member { Id = fields[0], Host = fields[1], Port = int.Parse(fields[2]) };
    if (requests) peer.Kinds.Add("go-echo");
    var members = new[] { provider.Self, peer };
    if (requests)
    {
        cluster.MemberList.UpdateClusterTopology(members);
        Console.WriteLine("JOINED requests");
        if (await Console.In.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(25)) != "request")
            throw new InvalidOperationException("Expected Go to initiate the reverse request");
        using var requestTimeout = new CancellationTokenSource(TimeSpan.FromSeconds(15));
        var request = new Proto.MessageEnvelope(PID.FromAddress(system.Address, "from-dotnet"), null,
            Proto.MessageHeader.Empty.With("interop", "dotnet-header"));
        var reply = await cluster.RequestAsync<PID>("go-target", "go-echo", request, requestTimeout.Token);
        if (reply?.Address != peer.Address || reply.Id != "go/from-dotnet/dotnet-header")
            throw new InvalidOperationException($"Unexpected reply from Go: {reply}");
        Console.WriteLine("PASS requests");
        await Console.In.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(10));
        return;
    }
    var broadcast = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
    system.EventStream.Subscribe<ActivationTerminated>(value =>
    {
        if (value.Pid?.Id == "broadcast-from-go") broadcast.TrySetResult(true);
    });
    var hash = Member.TopologyHash(members);
    cluster.MemberList.UpdateClusterTopology(members);
    await cluster.Gossip.SetStateAsync("interop.net", new StringValue { Value = "from-dotnet" });
    Console.WriteLine($"JOINED {hash}");
    var deadline = DateTime.UtcNow.AddSeconds(35);
    while (DateTime.UtcNow < deadline)
    {
        var state = await cluster.Gossip.GetStateSnapshot();
        if (state.Members.TryGetValue(peer.Id, out var other) &&
            other.Values.TryGetValue("interop.go", out var val) && val.Value.Unpack<StringValue>().Value == "from-go" &&
            other.Values.TryGetValue(GossipKeys.Topology, out var topo) && topo.Value.Unpack<ClusterTopology>().TopologyHash == hash &&
            other.Values.TryGetValue(GossipKeys.Heartbeat, out var hb) && hb.SequenceNumber > 0 && hb.Value.Unpack<MemberHeartbeat>().ActorStatistics != null)
        {
            Console.WriteLine($"PASS {peer.Id} {hash} {val.SequenceNumber}");
            await broadcast.Task.WaitAsync(TimeSpan.FromSeconds(15));
            cluster.MemberList.BroadcastEvent(new ActivationTerminated
            {
                Pid = PID.FromAddress(system.Address, "broadcast-from-dotnet"),
                ClusterIdentity = new ClusterIdentity { Kind = "test", Identity = "interop" }
            }, false);
            Console.WriteLine("BROADCAST received");
            await Console.In.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(35));
            return;
        }
        await Task.Delay(100);
    }
    throw new Exception($"Interop timed out with {await cluster.Gossip.GetStateSnapshot()}");
}
finally
{
    await cluster.ShutdownAsync();
}

static async Task RunFailoverAsync(Cluster cluster, Member self)
{
    var activeAddresses = new HashSet<string> { self.Address };
    while (await Console.In.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(45)) is { } line)
    {
        var fields = line.Split(' ');
        switch (fields[0])
        {
            case "topology":
                var members = new List<Member> { self };
                for (var i = 1; i < fields.Length; i += 4)
                {
                    var peer = new Member { Id = fields[i], Host = fields[i + 1], Port = int.Parse(fields[i + 2]) };
                    if (fields[i + 3] != "-") peer.Kinds.Add(fields[i + 3].Split(','));
                    members.Add(peer);
                }
                cluster.MemberList.UpdateClusterTopology(members);
                activeAddresses = members.Select(member => member.Address).ToHashSet();
                Console.WriteLine("JOINED failover");
                break;
            case "request":
                using (var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(15)))
                {
                    var identity = ClusterIdentity.Create(fields[1], "go-echo");
                    if (cluster.PidCache.TryGet(identity, out var cached) && !activeAddresses.Contains(cached.Address))
                        throw new InvalidOperationException($"Departed activation remained cached: {cached}");
                    var request = new Proto.MessageEnvelope(PID.FromAddress(self.Address, fields[2]), null,
                        Proto.MessageHeader.Empty.With("interop", fields[3]));
                    var reply = await cluster.RequestAsync<PID>(fields[1], "go-echo", request, timeout.Token)
                        .WaitAsync(TimeSpan.FromSeconds(15))
                        ?? throw new InvalidOperationException("No reply from Go");
                    Console.WriteLine($"REPLY {reply.Address} {reply.Id}");
                }
                break;
            case "stop":
                return;
            default:
                throw new InvalidOperationException($"Unexpected command: {line}");
        }
    }
}

sealed class StaticProvider(string[] kinds) : IClusterProvider
{
    public Member Self { get; private set; } = null!;
    public Task StartMemberAsync(Cluster cluster)
    {
        var (host, port) = cluster.System.GetAddress();
        Self = new Member { Id = cluster.System.Id, Host = host, Port = port };
        Self.Kinds.Add(kinds);
        cluster.MemberList.UpdateClusterTopology(new[] { Self });
        return Task.CompletedTask;
    }
    public Task StartClientAsync(Cluster cluster) => Task.CompletedTask;
    public Task ShutdownAsync(bool graceful) => Task.CompletedTask;
}
#endif
