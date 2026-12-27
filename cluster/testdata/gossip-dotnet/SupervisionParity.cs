using System.Collections.Immutable;
using Proto;

// Equivalent public strategy scenarios to Go's supervision_parity_test.go.
// Built against the unchanged source revision selected by canonical quality.
internal static class SupervisionParity
{
    public static void Run()
    {
        foreach (var all in new[] { false, true })
        {
            var first = PID.FromAddress("test", "first");
            var second = PID.FromAddress("test", "second");
            var reason = new Exception("original failure");
            var seen = new List<PID>();
            Decider decider = (child, failure) =>
            {
                Check(ReferenceEquals(reason, failure), "decider lost original reason");
                seen.Add(child);
                return child == first ? SupervisorDirective.Resume : SupervisorDirective.Restart;
            };
            var supervisor = new RecordingSupervisor(first, second);
            var strategy = Strategy(all, decider, 10, TimeSpan.FromSeconds(10));
            strategy.HandleFailure(supervisor, first, new RestartStatistics(0, null), reason, "first");
            strategy.HandleFailure(supervisor, second, new RestartStatistics(0, null), reason, "second");
            Check(seen.SequenceEqual(new[] { first, second }), "decider lost child PID");
            Check(supervisor.Actions.Count == 2, "unexpected action count");
            Check(supervisor.Actions[0].Directive == SupervisorDirective.Resume &&
                supervisor.Actions[0].Children.SequenceEqual(new[] { first }), "resume targets");
            var restart = supervisor.Actions[1];
            Check(restart.Directive == SupervisorDirective.Restart && ReferenceEquals(restart.Reason, reason), "restart cause");
            Check(restart.Children.ToHashSet().SetEquals(all ? new[] { first, second } : new[] { second }), "restart targets");

            // Old timestamps make zero/unlimited/expired-positive comparisons
            // independent of callback scheduling or short elapsed-time assumptions.
            foreach (var window in new TimeSpan?[] { TimeSpan.Zero, null, TimeSpan.FromSeconds(10) })
            {
                supervisor.Actions.Clear();
                var stats = new RestartStatistics(1, DateTimeOffset.UtcNow - TimeSpan.FromDays(1));
                strategy = Strategy(all, (_, failure) =>
                {
                    Check(ReferenceEquals(reason, failure), "retry decider reason");
                    return SupervisorDirective.Restart;
                }, 1, window);
                strategy.HandleFailure(supervisor, first, stats, reason, null);
                var expected = window is null ? SupervisorDirective.Stop : SupervisorDirective.Restart;
                Check(supervisor.Actions.Count == 1 && supervisor.Actions[0].Directive == expected, "retry window action");
                if (window is null) Check(stats.FailureCount == 0, "exhaustion did not reset history");
            }
        }
        Console.WriteLine("PASS supervision-deciders-windows");
    }

    private static ISupervisorStrategy Strategy(bool all, Decider decider, int retries, TimeSpan? window) =>
        all ? new AllForOneStrategy(decider, retries, window) : new OneForOneStrategy(decider, retries, window);

    private static void Check(bool condition, string message)
    {
        if (!condition) throw new InvalidOperationException(message);
    }

    private sealed record Action(SupervisorDirective Directive, PID[] Children, Exception? Reason = null);

    private sealed class RecordingSupervisor(params PID[] children) : ISupervisor
    {
        public IImmutableSet<PID> Children { get; } = children.ToImmutableHashSet();
        public List<Action> Actions { get; } = new();
        public void EscalateFailure(Exception reason, object? message) => throw new InvalidOperationException("unexpected escalation");
        public void RestartChildren(Exception reason, params PID[] pids) => Actions.Add(new(SupervisorDirective.Restart, pids, reason));
        public void StopChildren(params PID[] pids) => Actions.Add(new(SupervisorDirective.Stop, pids));
        public void ResumeChildren(params PID[] pids) => Actions.Add(new(SupervisorDirective.Resume, pids));
    }
}
