# etcd cluster provider

`NewWithConfig` accepts options after the base key and etcd client configuration:

```go
provider, err := etcd.NewWithConfig("/protoactor", clientv3.Config{
    Endpoints: []string{"127.0.0.1:2379"},
}, etcd.WithKeepAliveTTL(10*time.Second), etcd.WithRetryInterval(2*time.Second))
```

Import `time`, `github.com/asynkron/protoactor-go/cluster/clusterproviders/etcd`
and `go.etcd.io/etcd/client/v3` (as `clientv3`). Handle `err` before using the
provider in the cluster configuration.

`WithKeepAliveTTL` sets the requested lease TTL (default: 3 seconds), rounded
up to whole seconds for etcd. `WithRetryInterval` sets the delay between
keepalive or watch attempts (default: 1 second). Non-positive values use the
defaults. A longer TTL can tolerate longer interruptions, at the cost of slower
discovery of departed peers; it does not guarantee recovery.

Each watch attempt reads a complete membership snapshot and replaces the local
cache, then watches from the snapshot revision plus one. This also happens after
a closed or compacted watch, so missed deletions are removed and intervening
changes are replayed. A failed snapshot leaves the last known topology intact
until a later retry succeeds. Leadership reads do not advance the membership
watch cursor. Reads and watches use the same `<baseKey>/<clusterName>/` range,
so similarly named clusters do not share membership.

When a member's lease expires, the provider retains that running member in its
local topology. Its own DELETE and subsequent registration PUT events must not
remove it from the local MemberList. Genuine peer joins and departures still
update the topology. A client does not register itself or seed its own membership.

This local safeguard does not change cluster-wide blocked-member policy.
Another member that observes a departure can permanently block the departed
identity. Renewing a lease, increasing its TTL, or reducing the retry interval
does not unblock that identity on peers. Local membership retention therefore
does not establish that the same identity can rejoin every peer after a network
partition; that broader failure-detection policy is separate.

See the [Go/.NET membership comparison](../../../docs/changes/fk305-cluster-membership.md)
for the pinned sources, deliberate differences and verification coverage.
