# Singleton scheduler ownership across leadership notifications

Feature **F8** lets a cluster application developer retain the actors started
by an etcd or ZooKeeper singleton scheduler across repeated Leader notifications,
then retire them on demotion and start fresh actors on reacquisition. This is
background Go library behavior with no standalone UI or HTTP routes. The current
story is [F8-US1](user-stories/F8-US1.md); see the [inventory](README.md).

Reviewed against source on 2026-12-26, including merged change `f4bb6eee` (#1510).
The existing [singleton ownership rule](../rules/singleton-ownership.md) defines
the local ownership contract and asynchronous termination limit.

## Registration, leadership and recovery

1. Construct `etcd.NewSingletonScheduler(root)` or
   `zk.NewSingletonScheduler(root)` with the actor system's root context.
   Register actor functions with `FromFunc` or producers with `FromProducer`.
   Both return the scheduler for chaining; registration alone starts nothing.
2. Connect role notifications before starting the provider. For etcd, use
   `Provider.RegisterSingletonScheduler`, or pass
   `WithRoleChangedListener(scheduler)` to `NewWithConfig`. For ZooKeeper,
   pass `WithRoleChangedListener(scheduler)` to `New`; alternatively use
   `WithRoleChangedFunc(scheduler.OnRoleChanged)`. The callback argument uses
   the corresponding provider's `RoleType`.
3. On `OnRoleChanged(Leader)`, start only registrations that do not yet have
   an owned actor. Repeated Leader notifications retain existing actors.
   An empty scheduler is safe. Adding a registration while leader remains
   passive until another Leader notification; existing actors are retained
   when that notification starts the pending registration. Provider wiring
   does not promise an immediate notification when a scheduler is registered.
4. On `OnRoleChanged(Follower)`, send Poison to every owned actor and clear
   local ownership. Repeated Follower notifications do not poison that set again.
5. On a later Leader notification, all registrations remain available and start
   fresh actors. This is a new leadership period, not resumption of old actor
   state. Applications own any required persistence or external coordination.

Poison is asynchronous in production. Clearing local ownership does not wait
for Stopped, and reacquisition can start actors before the previous actors
finish terminating. The scheduler does not guarantee global exclusivity across
leadership periods or nodes, or fence external side effects. An actor stopping
independently while leadership remains unchanged has no scheduler-level liveness
monitor or automatic replacement in this contract. A new leadership period
starts the registrations again.

## Ownership and entry points

The [backend manifest](backend-entry-points.json) registers the `etcd-provider`
and `zookeeper-provider` slices. Each owns Go ports `NewSingletonScheduler`,
`SingletonScheduler.FromFunc`, `SingletonScheduler.FromProducer`,
`SingletonScheduler.OnRoleChanged` and `WithRoleChangedListener`. The etcd slice
also owns `Provider.RegisterSingletonScheduler`; the ZooKeeper slice also owns
`WithRoleChangedFunc`. These are library ports, not HTTP or election-service
wire endpoints. Provider construction and the broader election APIs are outside
the registered port inventory for this review.

| Source | Responsibility |
| --- | --- |
| [etcd/singleton.go](../../cluster/clusterproviders/etcd/singleton.go) | Passive registration, pending-only startup, retained ownership and demotion for etcd. |
| [zk/singleton.go](../../cluster/clusterproviders/zk/singleton.go) | The same scheduler lifecycle for ZooKeeper, using its own RoleType. |
| [etcd/config.go](../../cluster/clusterproviders/etcd/config.go) | Registers the etcd role listener option. |
| [etcd/etcd_provider.go](../../cluster/clusterproviders/etcd/etcd_provider.go) | Stores registered schedulers, invokes them on role transitions and demotes them during shutdown; also dispatches the configured listener. |
| [zk/config.go](../../cluster/clusterproviders/zk/config.go) | Registers listener or function adapter options. |
| [zk/zk_provider.go](../../cluster/clusterproviders/zk/zk_provider.go) | Dispatches role changes to the configured listener and notifies Follower during shutdown. |

## Reviewed evidence and limits

The exact Go declaration
[`TestSingletonSchedulerRoleNotifications`](../../cluster/clusterproviders/singleton_test.go)
is direct story evidence for both provider schedulers. It invokes their public
APIs and observes Started/Stopped events and PIDs from real actors. Synchronized
dispatch makes each notification an observation boundary, without sleeps or
assertions about private ownership slices. It covers empty notifications,
function and producer registration, repeated Leader, passive late registration,
pending-only startup, demotion of all actors, repeated Follower and a fresh PID
on reacquisition. This existing coverage is retained without duplicate tests.

The test calls role notifications directly. Live etcd/ZooKeeper elections,
provider listener delivery, shutdown integration, concurrent notifications,
asynchronous termination overlap and cross-node exclusivity have no mapped
behavioral test evidence in this feature review. Wiring is source-reviewed;
the synchronized test does not establish production termination timing.

This is inspected source and test-source evidence, not an execution receipt.
Native feature validation checks metadata, paths, joins and ownership.
Independent candidate validation and ordinary native quality supply separate
acceptance evidence.
