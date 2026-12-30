# Singleton actor ownership

Singleton schedulers must retain the PID of every actor started during a
leadership period until demotion sends Poison to that actor. Repeated Leader
notifications must not replace the owned set or respawn existing registrations.
Start only registrations that do not yet have an owned actor. Registration
itself remains passive; a later Leader notification can start pending entries.

On Follower, send Poison to the entire owned set and clear it so a later Leader
can start the registrations again. Poison remains asynchronous in production;
this local bookkeeping does not guarantee that actors on different leadership
periods or nodes never overlap during termination.

Protect this behavior at the public scheduler boundary with real actor lifecycle
observations. The shared ZooKeeper/etcd regression in
`cluster/clusterproviders/singleton_test.go` uses synchronous dispatch to observe
duplicate starts, retained ownership, demotion and reacquisition without sleeps
or assertions about private PID slices.

## Guardian initialization

Guardian lookup must serialize cold creation and publication for each strategy
in an actor system. Recheck the cache after acquiring the creation lock, and
publish only after the guardian's process registration and PID initialization
finish. `LoadOrStore(strategy, newGuardian(strategy))` does not provide this
guarantee: construction registers a process before the map chooses a winner,
leaving losing processes registered even if callers receive the winning PID.

`actor/guardian_test.go` forces two cache misses before allowing either lookup
to proceed. It observes the returned PIDs and real process registrations, rather
than asserting a lock implementation or relying on repeated scheduling races.
The registry's internal Load/Store interface permits that controlled interleaving;
production storage remains `sync.Map`. Root spawn parent selection remains
covered by `actor/root_context_test.go`.
