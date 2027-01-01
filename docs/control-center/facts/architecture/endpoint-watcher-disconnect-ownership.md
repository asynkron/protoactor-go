---
title: "Endpoint disconnect notifications could be separated from watch registration"
summary: "A private helper could notify each registered local watcher when an endpoint disconnects. The endpoint watcher would still check registrations and finish sending notifications before clearing them and stopping. AddressTerminated signals lost connectivity and does not establish whether the remote actor died."
component: "Disconnect notifications"
---

# Endpoint disconnect notifications could be separated from watch registration

Status: proposed for evaluation; no runtime change or accepted decision.
Owner: `remote`, specifically `endpointWatcher.connected` and `terminated`.
Task: fk677, Architecture Proposals, 2026-12-30.

## Evidence and existing ownership

Source inspected at `12796c1fc3e103252f72b1870ac4b11d10b2bc8d`:
[endpoint_watcher.go at that revision](https://github.com/asynkron/protoactor-go/blob/12796c1fc3e103252f72b1870ac4b11d10b2bc8d/remote/endpoint_watcher.go).
`connected` combines watch registration/removal, matching-registration validation
before forwarding `remoteTerminate`, and endpoint-disconnect notification fanout.
`terminated` handles late watches. Investigation's live gopls overview returned
all six file symbols without truncation; Build rechecked the source at the same
revision before drafting. No later checkout change superseded those observations.

Project Health nominated this file at revision
`0f7ddba88a1a0449556280a469ce09dfc7441d4c`, generated
`2026-12-30T03:19:08.766103261Z`: file maximum complexity 30, cyclomatic
complexity 25, nesting 5. The observation is stale and partial, with Go-version
and `examples/Makefile` parser warnings. These file metrics nominate inspection;
they do not establish method scores, a defect, measured maintenance cost or a
performance benefit. The observed concern is that changing disconnect fanout
requires reviewing registration authorization and actor lifecycle in the same
switch.

Investigation's bounded inventory imported eight architecture proposals without
failures, errors or truncation, and inspected ADRs 0001–0013 and watcher-related
references without finding an owner for this separation. Build's proposal scan
found only the distinct [remote batch proposal](remote-batch-decoding-and-dispatch.md),
whose boundary is envelope decoding and delivery policy. This is a bounded
existing-work check, not an exhaustive claim about future work.
[ADR 0010](../../../adrs/0010-native-remoting-interoperability.md) owns native
Go/.NET acceptance; [ADR 0012](../../../adrs/0012-authenticated-cluster-remoting.md)
owns cluster ingress authentication. Neither accepts watcher extraction.
Closed lifecycle task fk302 and transport audit fk53 supply behavioral and
historical context. Preserve the [connection lifecycle decisions](../../../remote/connection-lifecycle.md)
and [remoting recovery contract](../../../features/remoting-recovery.md), rather
than repeat recovery repairs, transport audits or the Go/.NET comparison.

## Proposed boundary and alternative

Evaluate a small private helper, or equivalent local separation, for disconnect
notification fanout over existing watch registrations. Keep registration and
removal, validated `remoteTerminate` forwarding, map clearing, behavior transition
and self-stop visibly owned by `connected`. The helper must finish its sends
before the caller clears registrations. Keep `terminated`'s late-watch handling
explicit. No helper signature, new interface, asynchronous work or implementation
is prescribed by this proposal.

Retaining the current explicit switch is a valid alternative: it keeps ordering
local. Reject extraction if it merely relocates nesting, hides lifecycle ordering,
splits authorization across helpers or needs a new concurrency/recovery policy.
Public APIs, dependencies, transport protocol, authentication, retries, delivery
guarantees and cluster failover are outside this evaluation.

## Invariants for any future candidate

| Boundary | Behavior to preserve |
| --- | --- |
| Registration | Ignore nil watcher/watchee inputs; retain PIDSet deduplication, removal and deletion of empty watcher entries. |
| Remote termination | Forward only for a matching active watcher/watchee registration, removing it first. Resolve the watcher through the local process registry and send `Terminated` with the original watchee and `Stopped` reason. Unmatched termination must not acquire notification authority. |
| Endpoint disconnect | Resolve each registered watcher locally; send `AddressTerminated` for each registered watchee when that local watcher exists. Finish notification sends before clearing the map, then become `terminated`, then request self-stop. This ordering concerns sends, not completion of recipient processing. |
| Late watches | Preserve `terminated`'s nil checks, local lookup and immediate `AddressTerminated` response to a late `remoteWatch`, plus its existing handling of other events. Do not redesign the transition/stop race. |
| Reconnection | `AddressTerminated` reports lost address connectivity, not proven remote application actor death. A new connection does not reinstall watches; applications explicitly register required watches again. Preserve endpoint identity and stale-event protection owned by the manager. |
| Security and recovery | Keep registration validation separate from transport authentication. Preserve existing ingress policy, local PID lookup and uncertain-send/no-replay semantics; this proposal adds no authority or delivery promise. |

## Evaluation that can support or reject extraction

Reuse `TestEndpointSendFailureRetiresOwnerAndReconnects` in
[endpoint_recovery_test.go](../../../../remote/endpoint_recovery_test.go). Build
inspected its real transport/actor boundary: channels, a request/reply barrier and
stream cancellation establish ordering; it observes remote `AddressTerminated`,
local writer/watcher completion and subsequent replacement replies. This is
existing coverage, not an executed result or proof of every registration case.
No new or modified tests are needed for this documentation delivery.

For a future runtime candidate, inspect remaining coverage before adding tests.
Where a real gap remains, observe literal expected notification recipients,
watchees and reasons at the receiving-process boundary after ordered registration,
unwatch and matching/unmatched termination inputs. Use explicit processing and
completion barriers to establish when observation is complete, including for
no-notification assertions. Cover deduplication and late watches only where not
already protected. The access-control negative test's 100ms absence window is
not deterministic evidence of notification absence; do not copy it or widen it.
Avoid sleeps, private helper call counts, source-shape assertions and duplicate
integration scenarios.

Support extraction only if independent observable behavior preserves the table
and review of a concrete diff makes disconnect notification ownership clearer
while leaving lifecycle ordering easy to locate. Reject or revise it for changed
recipients/reasons, authorization, cleanup ordering, late-watch behavior or more
fragmented ownership. Passing tests alone cannot establish clearer ownership;
lower complexity alone cannot establish correctness or speed.

This delivery is documentation only. No runtime experiment or acceptance command
ran in Build. Ordinary native `run-quality` targeting review owns lint, full tests
and service preparation, including Consul where applicable; its result is pending.
No Faktorial Runtime Notes section was supplied. No ADR, architecture-model
change or new prevention rule is required by this unaccepted evaluation, and it
extends none of the historical audit's compliance assurances.
