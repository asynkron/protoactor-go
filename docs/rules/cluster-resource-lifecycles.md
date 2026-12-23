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

Gossip delta construction must not mutate acknowledged watermarks. Capture only
the prepared send's offsets and merge them monotonically after acknowledgement,
so failed sends can retry and late acknowledgements cannot commit later sends.

Test these contracts at the registry/provider/informer boundary with literal
observable results, cancellable HTTP/client streams and completion signals.
Use deadlines only to fail hangs. Do not use sleeps, goroutine counts, private
retry counts or machine-speed thresholds as resource-lifecycle evidence.

See [the fk55 audit](../changes/fk55-cluster-performance-audit.md) for the source
findings, coverage and unexecuted operational limits behind this rule.
