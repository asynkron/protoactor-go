using Proto;
using Proto.Remote;
using Proto.Remote.GrpcNet;

// Direct transport coverage shares the pinned cluster fixture's build, but
// starts no cluster, provider, identity lookup or activation machinery.
internal static class RemotingInterop
{
    internal static async Task RunAsync()
    {
        var system = new ActorSystem().WithRemote(RemoteConfig.BindToLocalhost());
        await system.Remote().StartAsync();
        using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(60));
        try
        {
            var senderless = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            var observed = new HashSet<string>();
            var echo = system.Root.SpawnNamed(Props.FromFunc(context =>
            {
                if (context.Message is not PID payload) return Task.CompletedTask;
                if (payload.Id.StartsWith("senderless", StringComparison.Ordinal))
                {
                    var header = payload.Id == "senderless-header" ? "go-header" : "";
                    if (context.Sender is not null || (context.Headers.GetOrDefault("interop") ?? "") != header)
                        senderless.TrySetException(new InvalidOperationException("Go senderless metadata changed"));
                    else if (!observed.Add(payload.Id))
                        senderless.TrySetException(new InvalidOperationException("Duplicate senderless delivery"));
                    else if (observed.Count == 2)
                        senderless.TrySetResult(true);
                }
                else if (context.Sender is { } sender)
                {
                    context.Respond(new PID
                    {
                        Address = sender.Address,
                        Id = $"dotnet/{payload.Id}/{context.Headers.GetOrDefault("interop")}",
                        RequestId = sender.RequestId
                    });
                }
                return Task.CompletedTask;
            }), "dotnet-remoting");
            Console.WriteLine($"READY {system.Address} {echo.Id}");

            var fields = (await Console.In.ReadLineAsync().WaitAsync(timeout.Token))!.Split(' ');
            if (fields.Length != 2) throw new InvalidOperationException("Expected Go address and actor ID");
            var target = PID.FromAddress(fields[0], fields[1]);
            await senderless.Task.WaitAsync(timeout.Token);

            // Concurrent futures require each reply to reach its original caller.
            await Task.WhenAll(new[] { "first", "second" }.Select(async token =>
            {
                var request = new Proto.MessageEnvelope(PID.FromAddress(system.Address, token), null,
                    Proto.MessageHeader.Empty.With("interop", "dotnet-header"));
                var reply = await system.Root.RequestAsync<PID>(target, request, timeout.Token);
                if (reply?.Address != system.Address || reply.Id != $"go/{token}/dotnet-header")
                    throw new InvalidOperationException($"Unexpected Go reply for {token}: {reply}");
            }));
            system.Root.Send(target, PID.FromAddress(system.Address, "senderless"));
            system.Root.Send(target, new Proto.MessageEnvelope(PID.FromAddress(system.Address, "senderless-header"), null,
                Proto.MessageHeader.Empty.With("interop", "dotnet-header")));
            Console.WriteLine("PASS remoting");
            if (await Console.In.ReadLineAsync().WaitAsync(timeout.Token) != "stop")
                throw new InvalidOperationException("Expected stop after Go observed all deliveries");
        }
        finally
        {
            await system.Remote().ShutdownAsync();
            await system.ShutdownAsync();
        }
    }
}
