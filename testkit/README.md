# Mailbox barriers

Spawn a probe with its instrumented props to observe mailbox processing:

```go
probe := testkit.NewTestProbe()
pid := system.Root.Spawn(probe.Props())
// First interval includes the Started system entry.
if err := probe.ExpectMessages(0, 1, time.Second); err != nil {
    t.Fatal(err)
}
system.Root.Send(pid, "hello")
observation, err := probe.Barrier(time.Second)
if err != nil {
    t.Fatal(err)
}
if err := observation.ExpectUserMessages(1); err != nil {
    t.Fatal(err)
}
if err := observation.ExpectSystemMessages(0); err != nil {
    t.Fatal(err)
}
if err := observation.ExpectEmpty(); err != nil {
    t.Fatal(err)
}
// "hello" remains available through the ordinary GetNextMessage methods.
```

For an actor under test, attach a dedicated collector to its props:

```go
stats := testkit.NewTestMailboxStats(nil)
pid := system.Root.Spawn(actor.PropsFromProducer(newActor, testkit.WithMailboxStats(stats)))
// Use stats.Barrier, stats.ExpectMessages and stats.ExpectEmpty.
```

Use a new collector for each actor. `WithMailboxStats` selects an unbounded FIFO
user mailbox with the usual system-message priority. Barriers require this
option; receiver middleware alone cannot see system traffic handled outside
`Receive`. Existing manually spawned probes retain their ordinary read APIs;
use `probe.Props()` to enable the barrier helpers.

Each successful barrier closes an observation interval at a hidden user-queue
marker. Counts describe completed queue entries since attachment or the previous
successful barrier. The first interval includes `Started`; establish a baseline
barrier after spawning when lifecycle traffic should be excluded from a later
assertion. System traffic includes `Watch`, `Unwatch`, suspension and resumption,
even though those messages do not reach the probe. Counts follow the queue used,
so sending a system-typed payload through the user queue counts as a user entry.
Batch expansion follows the mailbox's existing rules.

The marker waits for earlier user entries and queued system traffic. Later
system traffic can overtake it and is included in that interval. Later user
entries follow it and belong to the next interval. Coordinate concurrent
producers when exact placement matters; posting order across producers is not
defined. No marker reaches the actor, probe buffer, event slices or counts.

Empty means that, at the barrier, no ordinary posted entry is awaiting its
completion callback in either queue or an active turn. A later user entry can
already be queued behind the marker, making the observation nonempty. This is
an instantaneous observation: future posts, asynchronous work, actor stashes
and unread probe messages are outside it. A panicking invocation produces no
completion callback and remains pending in the collector. No barrier resumes a
suspended actor or changes its lifecycle.

Every wait has one timeout budget, including serialization behind another
barrier and dispatch through a synchronous dispatcher. Zero selects one second;
a negative duration expires immediately. Call from the test, not the actor's
own turn. A full probe buffer blocks `Receive`, so drain ordinary probe messages
when testing more than its capacity. Timeouts return errors with partial actual
counts and do not advance the interval, even if the late marker eventually
runs. A completed barrier advances the interval even if a count or empty
assertion then fails. Count failures report expected and actual counts.

`Snapshot` returns copies of event slices under the collector's lock without
placing a barrier. Avoid concurrent access to the legacy public slices, and
avoid mutating shared message values. Snapshots and barrier observations can be
read without racing mailbox callbacks. Barriers never consume probe reads or
change the last retrieved sender.
