# F3-US1: Select cluster member addresses across counter boundaries

Feature: [F3 — overflow-safe cluster round-robin member selection](../cluster-round-robin.md).
Status: **current**. Role: actor application developer.

As an actor application developer, I want to repeatedly select cluster member
addresses so I can obtain an available address or an empty result without
out-of-range indexing when the counter crosses integer boundaries.

## Preconditions and flow

1. Supply a non-nil `MemberStrategy` with valid members. Membership stays stable
   during the reviewed sequential selection scenario.
2. Construct a selector with `NewSimpleRoundRobin(strategy)`.
3. Call `SimpleRoundRobin.GetByRoundRobin()` repeatedly.
4. Handle an empty string for no members, the sole member address for one member,
   or a rotating member address for multiple members.

Expected outcome: selection remains in bounds across signed and unsigned 32-bit
boundaries and uint64 wrap. Multiple-member selection uses an incremented atomic
uint64 counter and unsigned remainder before indexing. At uint64 wrap consecutive
results may repeat an address; rotation then continues. No stable first recipient
or uninterrupted fairness is promised.

## Failure, recovery and evidence

An empty member set returns an empty string. The caller handles that absence;
selection can resume when the strategy supplies members. The selector adds no
retry policy. An atomic counter does not make concurrent membership mutation safe.

The [feature page](../cluster-round-robin.md) records owning source, public Go
entry points and coverage limits. The [story manifest](features.json) maps Go
declaration `TestSimpleRoundRobinSelection` in `cluster/round_robin_test.go` to
direct evidence for empty, single-member, rotation and counter-boundary returned
addresses, including wrap repetition. The test is deterministic source evidence,
not an execution receipt. Concurrent membership mutation, end-to-end activation
and execution on a 32-bit target are not established by this source review.
Candidate manifest validation and ordinary native quality remain separate
acceptance checks.
