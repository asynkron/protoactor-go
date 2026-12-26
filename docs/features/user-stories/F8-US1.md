# F8-US1: Retain singleton actors until leadership is lost

Feature: [F8 - singleton scheduler ownership](../singleton-scheduler.md).
Status: **current**. Role: cluster application developer.

As a cluster application developer, I want repeated leadership notifications to
retain my scheduled actors and demotion to retire every owned actor, so repeated
notifications do not duplicate work and reacquisition can start fresh actors.

## Preconditions and flow

1. Create an etcd or ZooKeeper `NewSingletonScheduler` with a valid root
   context. Register functions or producers through `FromFunc` or `FromProducer`.
2. Before provider startup, wire etcd through `RegisterSingletonScheduler` or
   `WithRoleChangedListener`; wire ZooKeeper through `WithRoleChangedListener`
   or `WithRoleChangedFunc(scheduler.OnRoleChanged)`.
3. A Leader notification starts pending registrations. Repeated Leader retains
   the actors already started during that leadership period.
4. A late registration starts nothing immediately. A subsequent Leader
   notification starts only that pending registration. Provider registration
   does not itself guarantee an immediate notification.
5. Follower sends Poison to all owned actors and clears local ownership.
   Repeated Follower has no additional effect on that set. A later Leader
   starts fresh actors for all registrations.

Expected outcome: no duplicate starts from repeated Leader notifications,
demotion targets every owned actor, and reacquisition starts new actors.
An empty scheduler safely accepts either role notification.

## Failure and recovery boundaries

Production Poison is asynchronous: Follower does not wait for Stopped before
clearing ownership. Old and new actors may overlap across leadership periods
or nodes. External side effects need application-level coordination; this
contract provides no distributed fencing or global singleton guarantee.
Registrations survive demotion, but actor state does not automatically transfer
to the new actors. An independently stopped actor is not automatically replaced
by the scheduler while the same leadership period continues.

## Evidence

The [feature page](../singleton-scheduler.md) maps owning source and registered
Go ports. The [story manifest](features.json) records framework `go`, path
`cluster/clusterproviders/singleton_test.go`, exact declaration
`TestSingletonSchedulerRoleNotifications`, evidence type `direct`.

Both provider cases observe real actor lifecycle events under synchronized
dispatch, covering empty and repeated notifications, function/producer
registration, passive late registration, pending-only startup, demotion and
fresh actors on reacquisition. The test is retained as the scheduler boundary
proof; no duplicate documentation tests are added.

This is inspected test source, not an execution receipt. Live provider elections,
listener delivery, shutdown integration, concurrency and asynchronous overlap
remain outside mapped coverage. Structural manifest validation and ordinary
native quality are separate acceptance checks.
