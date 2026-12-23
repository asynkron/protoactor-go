using Google.Protobuf;
using Google.Protobuf.WellKnownTypes;
using Proto;
using Proto.Cluster;
using Proto.Cluster.Partition;
using Proto.Cluster.Gossip;
using Proto.Remote;
using Proto.Remote.GrpcNet;

var provider = new StaticProvider();
var system = new ActorSystem()
    .WithRemote(RemoteConfig.BindToLocalhost())
    .WithCluster(ClusterConfig.Setup("interop", provider, new PartitionIdentityLookup()));
var cluster = system.Cluster();
await cluster.StartMemberAsync();
try
{
    Console.WriteLine($"READY {system.Id} {system.Address}");
    var fields = (await Console.In.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(45)))!.Split(' ');
    var peer = new Member { Id = fields[0], Host = fields[1], Port = int.Parse(fields[2]) };
    var members = new[] { provider.Self, peer };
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

sealed class StaticProvider : IClusterProvider
{
    public Member Self { get; private set; } = null!;
    public Task StartMemberAsync(Cluster cluster)
    {
        var (host, port) = cluster.System.GetAddress();
        Self = new Member { Id = cluster.System.Id, Host = host, Port = port };
        cluster.MemberList.UpdateClusterTopology(new[] {Self});
        return Task.CompletedTask;
    }
    public Task StartClientAsync(Cluster cluster) => Task.CompletedTask;
    public Task ShutdownAsync(bool graceful) => Task.CompletedTask;
}
