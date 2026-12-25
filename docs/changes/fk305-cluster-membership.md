# Membership, discovery and gossip: Go and .NET

The comparison uses Go base `ed0f909986fb26df7731500f7179b8c6b64a54e3`
and .NET `6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Go links below refer
to the delivered source; the outcome column distinguishes repairs from retained
behavior. The pinned .NET sources were read through the GitHub connector.
This is a source comparison and a verification handoff, not a live partition
or cross-language deployment result. It covers the Product Info membership,
discovery and gossip inventory; placement and Pub/Sub remain separate work.

## Common behavior and deliberate differences

| Behavior | Go evidence | Pinned .NET evidence | Assessment and delivered outcome |
| --- | --- | --- | --- |
| Join and authoritative topology | [MemberList](../../cluster/member_list.go), `UpdateClusterTopology`, `getTopologyChanges`; [member-list tests](../../cluster/member_list_test.go), `TestMemberList_UpdateClusterTopology` | [MemberList.cs][net-members], `UpdateClusterTopology`; [ImmutableMemberSet.cs][net-set], `Equals` | Both compute active/joined/left sets from provider snapshots and exclude blocked IDs. Retained. Both use an ID-based topology hash for the unchanged-topology shortcut; Go additionally compares actual IDs to detect hash collisions. This work does not redefine same-ID metadata changes as a new incarnation. |
| Departure and topology propagation | [MemberList](../../cluster/member_list.go), `updateClusterTopology`, `publishChanges`; [gossip safety](../../cluster/gossip_safety_test.go), `TestMemberListPublishesInOrderDuringConcurrentUpdates` | [MemberList.cs][net-members], `HandleMemberLeave`, `TerminateMember`, `BroadcastTopologyChanges` | Both remove members, update member strategies and publish endpoint termination plus topology. Retained Go publication queue releases the lock around synchronous subscribers and preserves publication order under concurrent/reentrant updates. .NET's implementation is not a reason to remove that safeguard. |
| Fresh-identity reentry | [membership recovery](../../cluster/membership_recovery_test.go), `TestCluster_MembershipRecovery`; new [discovery regression](../../cluster/clusterproviders/etcd/discovery_test.go), `TestDiscoveryResyncAfterWatchLoss` | [MemberList.cs][net-members], blocking of `changes.Left` and filtering before join | Both permanently exclude a departed incarnation while accepting a new ID. The Go scenario removes the old ID and metadata, discovers a fresh ID at the same address, and rejects delayed old discovery. Existing recovery coverage also exercises PID-cache invalidation and a fresh ActorSystem. No block-list reset was added. |
| Simultaneous identities at one address | [MemberList](../../cluster/member_list.go), `getTopologyChanges`; [member schema](../../cluster/cluster.proto) | [ClusterTopologyBuilder.cs][net-topology], `RemoveDuplicateAddresses` | .NET selects the greatest member Age, then ID. Go has no corresponding Age field and retains provider-assigned IDs independently. No arbitrary address-based winner or public identity change was introduced. A snapshot proving the old member absent remains authoritative for fresh reentry; simultaneous conflicting registrations are not given new semantics here. |
| Local self and same-ID lease renewal | [MemberList](../../cluster/member_list.go), `localMemberID`, gossip block filtering; [etcd provider](../../cluster/clusterproviders/etcd/etcd_provider.go), `updateNodesWithSelf`, self watch filtering; `TestWatchLeaseRecoveryPreservesLocalMembership` | [MemberList.cs][net-members], `SelfBlocked`; [EtcdProvider.cs][net-etcd], lease/registration methods | Intentional Go difference: the running local member is retained when its own lease disappears; provider IDs can differ from ActorSystem.ID. .NET shuts down when its own ID is blocked. Go's safeguard is retained on resync as well as DELETE/PUT. It does **not** promise same-ID reentry on surviving peers that already blocked that ID; restart with a fresh actor-system identity is the recovery contract. |
| Gossip input, sequence and immutable sends | [state management](../../cluster/gossip_state_management.go), `setKey`, `mergeState`; [actor](../../cluster/gossip_actor.go), `acceptsGossip`; [interop tests](../../cluster/gossip_interop_test.go), `TestGossipRejectsUnknownAndBlockedBeforeMerge`, `TestGossipUpdateDoesNotExposeForwardedState`; [safety tests](../../cluster/gossip_safety_test.go) | [GossipStateManagement.cs][net-state], `MergeStates`; [GossipActor.cs][net-actor], `OnGossipRequest`, `SendGossipForMember` | Both accept newer sequence numbers, use local receipt timestamps and reject unknown/blocked senders at the actor boundary. Both protect in-flight values, through replacement/copying in Go and cloning in .NET. Go also filters blocked origins, self, nil and invalid entries during merge. Retained stronger Go guards. |
| Heartbeat expiration and graceful leave | [gossiper](../../cluster/gossiper.go), `gossipLoop`, `blockExpiredHeartbeats`, `blockGracefullyLeft` | [Gossiper.Dissemination.cs][net-loop], `GossipLoop`; [Gossiper.Consensus.cs][net-expiry], `BlockGracefullyLeft`, `BlockExpiredHeartbeats` | Both periodically process expiration and graceful-leave state. .NET delegates heartbeat expiration to its configured handler; Go checks local receipt timestamps and refreshes MemberList immediately through `blockMembers`. Go recognizes the provider's self ID and ActorSystem.ID. Retained; expiration tuning and self-shutdown policy are not changed here. |
| Stale gossip and late acknowledgements | [informer](../../cluster/informer.go), `UpdateClusterTopology`, `purgeBlockedMembers`, `GetMemberStateDelta`; `TestGossipSnapshotAndLateAcknowledgement` and `TestInformer_RejectsSelfAndBlockedAndNilState` | [Gossip.cs][net-gossip], `UpdateClusterTopology`, `Purge`, `CommitPendingOffsets` | Both purge departed state and obsolete offsets. Go keeps structured watermark keys for dotted provider IDs and rejects acknowledgement commits from older topologies. Delayed state for a blocked incarnation cannot restore it. Retained Go safeguards rather than copying .NET's dot-separated offset keys. |
| Topology dissemination and older Go peers | [gossiper](../../cluster/gossiper.go), `StartGossiping`; [informer](../../cluster/informer.go), `UpdateClusterTopology`; [interop tests](../../cluster/gossip_interop_test.go), `TestDotNetGossipWireContract`, `TestGossipRollingUpgrade`, `TestGossipMemberRemovalUpdatesRoutingAndBlockList` | [Gossiper.Dissemination.cs][net-loop], `StartGossipActorAsync`; [GossipActor.cs][net-actor] | Both gossip the resulting topology without local Joined/Left transitions, using `$gossip`. Go retains its legacy-name forwarding actor and eventstream fallback for rolling upgrades. The legacy Go endpoint has no direct .NET counterpart. No wire-format change. |

## Provider-specific comparison

| Behavior | Go evidence | Pinned .NET evidence | Assessment and delivered outcome |
| --- | --- | --- | --- |
| etcd startup and reconnect snapshots | [etcd provider](../../cluster/clusterproviders/etcd/etcd_provider.go), `fetchNodes`, `keepWatching`, `updateNodes`; [discovery tests](../../cluster/clusterproviders/etcd/discovery_test.go) | [EtcdProvider.cs][net-etcd], `StartWatchForMemberChangesTask` rereads the full range in its watch callback | Repaired Go's add-only cache and unversioned watch: every attempt now replaces the cache from a complete snapshot and watches inclusively from snapshot revision + 1. Closed/compacted streams use the existing cancellable retry loop and take a new snapshot. Empty snapshots purge remote ghosts. Failed snapshots preserve the last known topology. .NET callback range rereads support authoritative reconciliation but do not establish Go-style snapshot/watch continuity; this implementation uses etcd's native revision contract. |
| etcd leadership cursor and event batches | [etcd provider](../../cluster/clusterproviders/etcd/etcd_provider.go), `keepWatching`, `updateLeadership`, `handleWatchResponse`; `TestDiscoveryResyncAfterWatchLoss` | [EtcdProvider.cs][net-etcd], separate campaign API and full-range callbacks | Leadership reads no longer share a mutable revision with the membership watch. Tests place a join between snapshot and watch while a leadership read sees a later revision. Put then Delete for an unseen member in one response now resolves to absent. Go's lease-based singleton scheduling has no direct implementation counterpart in .NET's campaign API; election policy is retained. |
| etcd identity, namespaces and client ownership | [etcd README](../../cluster/clusterproviders/etcd/README.md); [lifecycle tests](../../cluster/clusterproviders/etcd/lifecycle_test.go), `TestClientShutdownPreservesRegistrations`, `TestShutdownJoinsBackgroundWorkDespiteDeregistrationFailure`; [discovery tests](../../cluster/clusterproviders/etcd/discovery_test.go) | [EtcdProvider.cs][net-etcd], `MemberKey`, `StartClientAsync`, `ShutdownAsync` | Retained Go `<cluster>@<ActorSystem.ID>` identities, registration schema, TTL/retry options and caller-owned clients; .NET uses ActorSystem.ID and its own configured member prefix. Both client startup paths omit registration. Go snapshot/watch ranges now both end at the cluster's `/` boundary, excluding similarly prefixed sibling clusters. Go's cancel/join-before-deregister shutdown remains stronger than copying .NET shutdown ordering. This is behavior parity, not a claim that the two provider registration schemas are interchangeable. |
| Kubernetes list/watch and relabel recovery | [provider](../../cluster/clusterproviders/k8s/k8s_provider.go), `watchPods`, `processPodEvent`; [unit tests](../../cluster/clusterproviders/k8s/k8s_provider_unit_test.go), `TestWatchPods_ListResyncPurgesGhostPodsAndHandlesWatchError`, `TestWatchPods_RelabeledPodRemovedFromCluster` | [KubernetesClusterMonitor.cs][net-k8s], `Poll`, `Watch`, `GetListTask` | Both poll before watching and remove absent pods on reconciliation. Direct source read refines the investigation note: .NET Poll retains a cache **but removes UIDs absent from the returned list**. Go replaces the map and resumes at ResourceVersion; it also removes relabeled pods immediately. .NET skips invalid relabel events and does not pass the list resource version into Watch. Retained Go behavior and existing deterministic coverage. |
| Kubernetes namespace, labels, readiness, duplicate IDs | [provider](../../cluster/clusterproviders/k8s/k8s_provider.go), `mapPodsToMembers`; [unit tests](../../cluster/clusterproviders/k8s/k8s_provider_unit_test.go), namespace/validation/client cases and `TestMapPodsToMembers_ValidationAndDuplicateMemberID` | [KubernetesClusterMonitor.cs][net-k8s], `IsValidClusterPod`, `UpdateTopology`, namespace lookup | Both scope discovery to cluster labels and a namespace, and filter unusable pod status. .NET admits a running local pod before readiness; Go's existing validation/readiness rules and deterministic duplicate-ID winner remain deliberate provider requirements. No equivalent duplicate-ID selection is present in the inspected .NET monitor. No Kubernetes adaptation was justified. |

## Verification and operational bounds

`TestDiscoveryResyncAfterWatchLoss` drives literal snapshots and finite watch
events through the production provider into public `ClusterTopology` events and
MemberList snapshots, for member/client modes and closed/compacted streams. It
covers a missed deletion, fresh identity and kinds, a snapshot-to-watch join,
a later leadership read, batched Put/Delete, delayed stale discovery, sibling
cluster isolation and an empty resync. `TestDiscoveryFailedSnapshotPreservesMembership`
protects the failed-read boundary. These tests contain no sleeps or speed
assertions. Existing lease, lifecycle, Kubernetes, gossip and recovery tests
remain the owners of their respective contracts; they are not duplicated here.
The lease-recovery test's redundant private topology-construction assertion was
removed; its public event and MemberList assertions retain the behavior proof.

The bounded naming scan covered actor, remote, cluster and testkit. Relevant
etcd read/event locals were clarified, the shared unused revision field was
deleted, and changed code adds no exported API. No new dependency, configuration
or architecture decision is required. The existing cluster resource-lifecycle
rule records the snapshot/watch prevention rule. There were no task-specific
Faktorial Runtime Notes or additional compliance constraints to apply.

Only formatting and `git diff --check` run in Build. Lint and tests are pending
native `run-quality` targeting review. The canonical Windows `.\make.cmd quality`
owner runs the shared revive lint, uncached full root tests (including cluster),
and required service readiness. It borrows healthy dedicated services or starts
isolated services, including Consul 1.21.4, etcd and ZooKeeper; missing service
readiness fails acceptance. Kubernetes integration retains its environment-based
skips. Review must use the verifier's actual passed/failed/skipped evidence;
this document does not assert execution or live convergence has passed.

Recovery remains bounded by provider retry delay and a successful authoritative
read/watch. Self retention protects only the running member's local view; a
surviving peer's permanent block still requires a fresh incarnation to reenter.
No live network-partition, production-service or .NET execution was performed.

[net-members]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Membership/MemberList.cs
[net-set]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Membership/ImmutableMemberSet.cs
[net-topology]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Membership/ClusterTopologyBuilder.cs
[net-etcd]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster.Etcd/EtcdProvider.cs
[net-k8s]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster.Kubernetes/KubernetesClusterMonitor.cs
[net-state]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Gossip/GossipStateManagement.cs
[net-gossip]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Gossip/Gossip.cs
[net-actor]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Gossip/GossipActor.cs
[net-loop]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Gossip/Gossiper.Dissemination.cs
[net-expiry]: https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/Gossip/Gossiper.Consensus.cs
