# Cluster resource lifecycles

Cluster/provider registrations own the callbacks, watches, timers and workers
they start. Replacing or removing a registration must release its old callback
and subscriptions without removing another registration's shared-key entries.

For background work, retain the native cancellation handle and an observable
completion boundary. Stop requests and retry waits before deregistration can be
undone by another writer. Run cleanup even after partial startup or a failed
deregistration. `Ticker.Stop` alone does not release a goroutine receiving from
the ticker channel. Stop and join watches before returning from shutdown; keep
caller-supplied clients open unless the API explicitly transfers ownership.

Recover discovery watches with a complete authoritative snapshot, replacing the
old cache even when the snapshot is empty. Start the new watch at the snapshot's
continuation revision, and retain that cursor in the watch attempt rather than
shared state that unrelated reads can advance. Use the same bounded namespace
for snapshot and watch. A failed list must not publish an empty topology.
Preserve local lease recovery separately from permanent departed-incarnation
blocking; a fresh snapshot does not authorize reviving a blocked identity.

Let an HTTP server close its tracked listener before performing raw-listener
fallback cleanup. Keep the fallback for shutdown before Serve registration;
ignore an already-closed error only there, while retaining operational close
errors. The automanaged lifecycle tests cover serving readiness, a registered
listener whose Accept is still returning, pre-Serve cleanup and close failures.

Gossip delta construction must not mutate acknowledged watermarks. Capture only
the prepared send's offsets and merge them monotonically after acknowledgement,
so failed sends can retry and late acknowledgements cannot commit later sends.

Test these contracts at the registry/provider/informer boundary with literal
observable results, cancellable HTTP/client streams and completion signals.
Use deadlines only to fail hangs. Do not use sleeps, goroutine counts, private
retry counts or machine-speed thresholds as resource-lifecycle evidence.

See [the fk55 audit](../changes/fk55-cluster-performance-audit.md) for the source
findings, coverage and unexecuted operational limits behind this rule.
