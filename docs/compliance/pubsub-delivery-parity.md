# Pub/sub delivery comparison (fk307)

## Revisions and reused work

Go investigation: `ed0f909986fb26df7731500f7179b8c6b64a54e3`.
Build base: `e80f257d8e04b67f930bf860c91c625d921dd11c`; the intervening
change only added an OTel checkpoint and did not repair pub/sub.
The .NET reference is `6a5706283022e865f0e490e85ec7a7c5f4f891e0`.

Before editing on 2026-12-25, the GitHub connector reported
[PR #1487](https://github.com/asynkron/protoactor-go/pull/1487) open,
unmerged and mergeable, head `40112eed69394090003b1c1acdf90db1d8e92572`,
base `3a81bf488798af045bf46c2f9a74bc1485db1068`, with 17 changed files.
Its code had not landed in the assigned checkout. This change selectively reuses
its future/request/lookup cancellation, delivery reentry, client endpoint watches,
publisher comments and producer cancellation handling. Its receive-helper API
and unrelated multi-member idle-storage scenarios are excluded. Its PR-reported
test runs are historical claims, not acceptance for this candidate.

## Refreshed base integration

The first Build handoff was returned before quality because dev advanced.
Faktorial merged base `30e362a5340f07d7ca9a47cfc574b08203d292ac` into candidate
`2e3bff3ddc8b826ba8c6813e57cf99cc72bf4473`. Incoming remoting changes isolate
codec failures per envelope and bind endpoint lifecycle events to their owner.
The pub/sub cleanup now consumes registered watch notifications only, so stale
raw events cannot bypass the remote manager's connection-owner checks.
The endpoint integration covers both full client shutdown and delivery-actor
stop with the connection still usable. No quality failure or pass preceded this
base refresh.

## Comparison and outcome

The .NET links below are pinned to that reference revision. Go paths refer to
this implementation and its committed tests.

| Behavior | Go owner and evidence | .NET source | Assessment and outcome |
| --- | --- | --- | --- |
| Slow subscriber and later batches | `cluster/pubsub_delivery.go`, `TestPubSubDeliveryDispatchesWhileSubscriberIsBusy` | [PubSubMemberDeliveryActor.ReceiveAsync](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PubSub/PubSubMemberDeliveryActor.cs) uses ReenterAfter over all delivery tasks | Confirmed gap repaired: Go dispatches on the mailbox and collects results through ReenterAfter. A pending acknowledgement no longer blocks later batch dispatch. The synchronized test also checks order across two later batches sharing a recipient. |
| Publisher cancellation and deadlines | `cluster/pubsub_publisher.go`, `cluster/default_context.go`, `actor/future.go`; `TestPubSubPublisherStopsWaiting` | [Publisher.Initialize and PublishBatch](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PubSub/Publisher.cs) forward CancellationToken to RequestAsync | Confirmed gap repaired: default Go publisher propagates caller context through lookup and response waiting and stops new retry attempts when cancellation is observed. Tests admit the actual request before cancelling or advancing a virtual deadline. |
| Cancellation during activation | `cluster/identitylookup/disthash/identity_lookup.go`, `manager.go`; `TestPublisherCancellationDuringActivation` | Publisher's asynchronous request path receives the token; no identical Go optional-interface API exists in .NET | Go extends its native lookup compatibly with GetWithContext. A real admitted partition activation is held while publication is cancelled. Legacy custom lookups remain cooperative synchronous calls. |
| Producer disposal | `cluster/pubsub_producer.go`; `TestPubSubProducerDisposeCancelsAdmittedWork` | [BatchingProducer.DisposeAsync and PublishBatch](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PubSub/BatchingProducer.cs) cancel and await the loop, linking publication to its token | Repaired for the real default publisher during initialization and publication. Disposal stops admission and settles active and queued receipts as cancelled. The publishing error handler is bypassed for producer cancellation. Existing Go cancellable retry delays remain; .NET's shown retry Task.Delay has no cancellation token. |
| Dead PID versus slow acknowledgement | `cluster/pubsub_delivery.go`, `pubsub_topic.go`; `TestPubSubDeliveryFailurePersistsCleanup`, `TestTopicDeliveryFailureLoggingAndCleanup` | [Member delivery](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PubSub/PubSubMemberDeliveryActor.cs) distinguishes dead letter and timeout; [TopicActor](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/PubSub/TopicActor.cs) removes unreachable PID reports | Preserved: dead-letter PID failures authorize removal; timeouts and virtual identities remain. The real delivery actor reports through cluster requests to the real topic and recording store. Go additionally checks the report sender's address; an unrelated address cannot remove the PID. |
| Disconnected client | `cluster/pubsub_topic.go`, `remote/endpoint_watcher.go`; `TestTopicPrunesDisconnectedClient`, `TestTopicDisconnectPersistsOnlyWatchedAddress` | TopicActor requests member delivery so it can receive DeadLetterResponse; its handler removes one matching address subscription | Confirmed Go gap repaired using existing endpoint/watch evidence. Topic watches nonmember client delivery actors and handles registered Stopped and AddressTerminated notifications, then persists removal of all PIDs at that watched address. Other addresses and virtual identities remain. Stopped covers graceful shutdown before the connection closes. Raw endpoint events are left to the remote manager's owner validation. No exact .NET counterpart exists for these Go endpoint/watch APIs. |
| Member departure, activation and persistence | `cluster/pubsub_topic.go`; `TestTopicMemberDeparturePreservesStoreRollback`, `TestTopicPreservesSubscriptionsOnStoreFailure` | TopicActor removes PIDs on topology.Left, also prunes nonmember PIDs on activation, and saves after removal | Keep Go's explicit-departure cleanup and rollback on a store error. Do not copy .NET's activation pruning: valid clients are absent from topology. Persisted clients are watched after load, including a successful retry of a failed initial load. Virtual identities survive departure of their current host. |

The issue-named `cluster/pubsub_batch.go` preserves envelope order through
transport and mailbox unrolling; its wire representation is unchanged.
`cluster/cluster_test_tool/pubsub_test.go` is commented out and is not active
coverage. It is not revived. The active topic and producer cases remain the
owning proofs for their existing contracts.

## Actual guarantees and limits

- Successful publication acknowledges the topic's forwarding attempt to member
  delivery actors, not subscriber processing or durable delivery. There is no
  end-to-end subscriber acknowledgement returned to the publisher.
- A delivery actor dispatches batches serially on its mailbox. Envelope order
  within a batch and dispatch order to a stable shared recipient along that path
  are preserved. Completion reports may arrive in a different order. Concurrent
  publishers, membership/activation changes, retries and different routes do not
  establish global ordering.
- SubscriberTimeout bounds each subscriber response future after PID resolution.
  Go uses the configured duration directly; .NET truncates it to seconds.
  Identity resolution itself remains synchronous on topic/delivery turns and
  can delay dispatch. This work removes acknowledgement blocking, not that
  separate lookup limit.
- Caller cancellation/deadline ends default publisher lookup/response waiting.
  It does not retract forwarded messages or undo subscriber effects. A reply
  racing cancellation may already have completed successfully. WithTimeout,
  retry count, RetryAction and sender-context options remain available.
  WithTimeout supplies each response future and the retry-admission window;
  it is not a hard aggregate bound over legacy synchronous lookup/callback code.
- Existing Context and IdentityLookup interfaces are unchanged. Custom Context
  implementations must optionally implement RequestWithContext to interrupt
  their calls; custom lookups must implement GetWithContext. Otherwise only
  pre-call/post-lookup checks are possible. A blocking custom publisher, retry
  callback or store can still delay shutdown. An arbitrary custom Future must
  eventually return from Result to release its fallback waiter goroutine.
- Timeout alone never removes a subscription. A known member departure,
  authenticated-address unreachable-PID report, or watched client endpoint
  failure does. A temporary endpoint outage may remove PIDs; applications must
  resubscribe. Failed persistence rolls removals back and retains the consumed watch record to avoid a dead-actor rewatch loop; another failure signal can retry cleanup. Cleanup is not promised
  to succeed while the store is unavailable. The default empty store does not
  retain subscriptions across activations.
- Member delivery does not automatically redeliver failed batches. Cluster
  request retries, producer retry policy or application resubmission can repeat
  a dispatch after an uncertain response. There is no deduplication or
  exactly-once guarantee.

## Resource and compatibility assessment

The architecture uses existing actors, futures, EventStream and store paths;
no dependency, protocol or remote lifecycle redesign is introduced.
[ADR 0011](../adrs/0011-pubsub-delivery-lifetimes.md) records the compatibility
and lifetime tradeoffs. Naming was scanned in actor, remote, cluster and testkit;
relevant repairs include getPID, descriptive delivery parameters, producer
contexts and throttle count. Changed/new handwritten exports have comments.

Each overlapping batch retains O(S) futures/continuations for S recipients
until responses or timeout. Aggregate in-flight work is not capped, so sustained
overload can increase memory retention. Producer MaxQueueSize only bounds queued
message count. Cancellation adds a result channel/callback for native futures;
background-context requests keep the direct Result path. PID resolution shares
one cache/metrics path without adding a clock read when metrics are disabled.
Client watches use one entry per distinct remote client address and reconcile
against subscriptions, removing watches on unsubscribe/stop. Persistence remains
an O(S) snapshot. No measured throughput, allocation or no-regression claim is
made; older source observations are in [fk56's historical audit](pubsub-performance-audit.md).

## Coverage and verification ownership

The reused delivery and cancellation tests were replaced with readiness,
quiescence and virtual-time cases: elapsed three-second success thresholds did
not prove the pending-acknowledgement contract. Client cleanup now observes
persisted-write notifications instead of polling. Real endpoint integration
keeps a harness deadline solely to fail a missing signal. No existing active
test was deleted. Unrelated idle-storage and helper-API tests from PR #1487 were
not imported.

A live native QuickDup scan covered 168 production Go files in actor, remote,
cluster and testkit. Its top three families were existing throttle and etcd/zk
provider code outside this change. They remain outside scope; this bounded
ranking does not prove pub/sub has no duplication. The duplicated PID-cache
and metrics resolution branches were consolidated through the existing owner.

Only formatting and git diff --check run in the Build session. No tests, lint,
typechecks or quality gate have been run for this candidate by Build.
Ordinary native run-quality targeting review owns acceptance. The current
Windows make.cmd quality runs revive lint, service startup including Consul,
and uncached root-module ./... tests (including cluster), plus its existing
additional checks. Its retained result must establish the issue's lint/full-suite
requirements; failures or unavailable services remain failures/unknowns, not
passing claims. There are no separate code-proof script obligations.

There is no Faktorial Runtime Notes section in the assigned task.

## Verification repair

Native quality run
`0876f6a8-5bcf-4a8b-91db-e4c59906c682-build-dntuvsh7ji4g-quality`
on `85421abc283504bc227a4dd73d3f2f5a9fac07ae` failed in
`TestPubSubDeliveryFailurePersistsCleanup`: after its assertions, synctest
reported a blocked dead-letter logging throttle goroutine. The slow subscriber's
late response correctly reached an expired future and started another log timer.
The panic also left unrelated paused cluster tests without terminal results.

The fixture now constructs its actor system with the existing zero
DeadLetterThrottleInterval option. Dead-letter responses, real topic/delivery
actors, the virtual subscriber timeout and persisted cleanup assertions remain
unchanged. Log rate policy is outside this test's contract; no test is deleted
or product failure behavior mocked. Production configuration is unchanged.
The retained log includes lint warnings and passing race/386 phases, but no
complete cluster or overall quality acceptance. The repair requires ordinary
native run-quality; no agent-session test run is claimed.
