# Cluster identity, placement and host-loss recovery

fk306 compares Go input `ed0f909986fb26df7731500f7179b8c6b64a54e3` with .NET
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Go links refer to the implementation
delivered with this document. The frozen .NET links below also identify the real
peer fixture pin. Product Info's older Go snapshot is background, not evidence
about current Go behavior.

## Inventory

| Behavior | Go evidence | .NET evidence at the pinned revision | Assessment and outcome |
| --- | --- | --- | --- |
| Identity equality | [ClusterIdentity](../../cluster/cluster_identity.go), [PID cache](../../cluster/pid_cache.go), [placement](../../cluster/identitylookup/disthash/placement_actor.go) | [BaseActivatorActor](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/BaseActivatorActor.cs), [ClusterContracts.proto](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/ClusterContracts.proto) | Both identify actors by kind and identity. .NET uses protobuf value keys. Go's PID cache was already unambiguous, but placement joined the components with a slash. Placement and its reverse index now use a private value pair. Kind `a/b`, identity `c` remains distinct from kind `a`, identity `b/c`. Public display and wire formats stay unchanged. |
| Cold lookup and reuse | [Manager.Get](../../cluster/identitylookup/disthash/manager.go), placement above, `TestPlacementIdentityIsolation` in [recovery tests](../../cluster/identitylookup/disthash/recovery_test.go) | [PartitionActivatorLookup](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PartitionActivator/PartitionActivatorLookup.cs), BaseActivatorActor above | Both ask the selected activator and reuse a live activation. The new Go test observes replies from each requested kind, stable repeated lookup and independent reactivation after termination, under both constructors. |
| Eligible host choice | [Rendezvous](../../cluster/rendezvous.go), `TestDotNetRendezvousPlacement` in [vectors](../../cluster/rendezvous_test.go) | [PartitionActivatorSelector](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PartitionActivator/PartitionActivatorSelector.cs), [RendezvousFast](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PartitionActivator/RendezvousFast.cs) | Both select only hosts of the kind. Default Go intentionally keeps FNV placement. Opt-in retains .NET address ordering, MurmurHash2/XOR scoring and single-host behavior. No hash change is needed. |
| Activator names and opt-in | [Constructors and Setup](../../cluster/identitylookup/disthash/identity_lookup.go) | [PartitionActivatorManager](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PartitionActivator/PartitionActivatorManager.cs) | Default Go keeps `partition-activator`; `NewDotNetCompatible` keeps `$partition-activator` and compatible routing. All Go members in a mixed cluster must opt in. No silent pure Go migration. |
| Caching and failed delivery | [DefaultContext](../../cluster/default_context.go), PID cache above, `TestDefaultContextFailedRequestPreservesReplacement` in [context tests](../../cluster/default_context_test.go) | [DefaultClusterContext](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/DefaultClusterContext.cs), [PidCache](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PidCache.cs) | Both cache successful lookups and conditionally remove attempted PIDs, preserving concurrent replacements. Go `Request` retries timeout/dead letter failures. `RequestFuture` intentionally returns the first sender future immediately and retries lookup only. Preserve that API distinction. |
| Departed-member invalidation | [Cluster subscription](../../cluster/cluster.go), [MemberList](../../cluster/member_list.go), `TestClusterRequestAfterHostRemoval` in recovery tests | [Cluster subscription](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Cluster.cs), [MemberList](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Membership/MemberList.cs), PidCache above | Both consume existing membership events and evict departed addresses. The Go regression warms the caller cache, removes the actual host, checks eviction before sending, then observes the survivor and replacement PID. No membership interface change is needed. |
| Reactivation after host loss | Recovery tests above, `TestDotNetClusterFailover` in [peer tests](../../cluster/identitylookup/disthash/dotnet_test.go), [.NET fixture](../../cluster/testdata/gossip-dotnet/Program.cs) | PartitionActivatorLookup, PartitionActivatorSelector and Cluster above | The next request for the same identity must reach the surviving eligible host after membership removal. Pure Go coverage runs under both modes. Existing real Go-to-.NET and .NET-to-Go scenarios now run through native quality, with cache eviction checks and echoed payload/header/address observations. Execution is pending verification. |
| Topology movement and stale-owner requests | Manager/placement above, `TestManagerTopologyProgressWhileActivationPending`, `TestPlacementActor_HardeningAndSpoofProtection` | [PartitionActivatorActor](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PartitionActivator/PartitionActivatorActor.cs), PartitionActivatorManager above | Both install routing before sending topology to placement and poison moved activations. .NET forwards wrong-owner requests and removes caches whose owner changed. Go intentionally rejects stale-owner requests for `Request` to retry; moved live PIDs can stay cached until termination/failure. This is eventual recovery, not a lease or synchronous migration guarantee. Raw remote topology cannot impersonate Go's private local message. Preserve these policies. |
| Directory/storage lookup modes | disthash constructors above | [PartitionIdentityLookup](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Partition/PartitionIdentityLookup.cs) | .NET's separate partition identity directory, placement strategies and handover modes have no direct counterpart in this Go lookup. They are outside this compatibility mode. Introducing directory/storage infrastructure would change the capability rather than repair this defect. |

## Recovery bounds

Acceptance starts after supported membership removal, not when a machine first
becomes unreachable. Tests explicitly publish survivors through
`MemberList.UpdateClusterTopology`. They do not measure Consul/gossip failure
detection latency or prove split-brain prevention.

Go failover requests use a three-second send timeout and one attempt with no
retry delay. Placement lookup retains its five-second future timeout: the
composed lookup/send budget is eight seconds, not a three-second end-to-end
deadline. A stale PID cannot be hidden by a second send attempt. .NET failover
requests use a 15-second cancellation token and a 15-second `WaitAsync` bound.
Fixture process deadlines only bound a hung harness. No speed comparison is
asserted and no deadline was increased to mask a failure.

General Go `Request` checks timeout between attempts and gives each send the
full configured timeout; custom retry actions may also block. It does not
promise a strict end-to-end deadline. Changing that API, cancelling arbitrary
sender contexts or changing `RequestFuture` delivery semantics is outside this
repair. Reassess separately if applications need a deadline spanning all work.

## Verification

[Canonical quality](../../internal/quality/README.md) owns revive lint, uncached
root tests (including `cluster/...`), required local services including Consul,
and the real .NET fixture phase. The [fixture guide](../../cluster/testdata/gossip-dotnet/README.md)
describes prerequisites. Native quality builds the authored fixture against
the exact pin in an owned temporary checkout and requires gossip, requests and
both failover directions to pass. Missing SDK/runtime, fetch/restore/build
failure, missing/skipped scenarios and cleanup errors fail quality. Vectors
never substitute for peer execution.

Build formatted Go files and checked Git whitespace. Test, lint and mixed-runtime
results remain pending native verification. Existing PID replacement,
termination, spoof protection and placement vectors retain their independent
behavior contracts.
