# Overflow-safe cluster round-robin member selection

Feature **F3** lets an actor application developer repeatedly select cluster
member addresses without an out-of-range index when the selection counter crosses
integer boundaries. This is background Go library behavior with no HTTP routes
or standalone UI. The current story is [F3-US1](user-stories/F3-US1.md).
See the [inventory](README.md) for manifests and identity policy.

Reviewed against source on 2026-12-24, including merged changes `d4adf57e`
and `46943dac`.

## Selection behavior

Construct a selector with `cluster.NewSimpleRoundRobin(strategy)`, supplying a
non-nil `MemberStrategy` with a valid member collection. Repeated calls to
`SimpleRoundRobin.GetByRoundRobin()` inspect the strategy's current members:

- No members returns an empty string.
- One member returns that member's address on every call.
- Multiple members increment an atomic uint64 counter and take unsigned
  remainder by the member count before indexing, then return the member address.

Taking remainder before indexing keeps the index in bounds on 32-bit systems
and across uint64 counter wrap. At wrap the counter restarts at zero; consecutive
selections may repeat an address before rotation continues. This does not promise
uninterrupted fairness or a stable first recipient.

If the result is empty, the caller must handle the absence of members. Selection
can resume when the strategy supplies members; the selector adds no retry policy.

## Ownership and limits

[round_robin.go](../../cluster/round_robin.go) owns `NewSimpleRoundRobin` and
`SimpleRoundRobin.GetByRoundRobin`. Both public Go APIs are recorded under the
`cluster-round-robin` slice in the [backend manifest](backend-entry-points.json).
[member_strategy.go](../../cluster/member_strategy.go) defines the supplied
`MemberStrategy`; the default strategy delegates activator selection to this
selector and uses rendezvous selection for partition identity lookup.

The atomic counter does not establish safety for concurrent mutation of the
strategy's member collection. The documented selection scenario assumes valid,
stable membership during each call. There is no end-to-end delivery, activation,
concurrent-membership or latency guarantee in this inventory entry.

## Reviewed evidence

The Go test declaration
[`TestSimpleRoundRobinSelection`](../../cluster/round_robin_test.go) is direct
story evidence: it calls the public selector and compares returned addresses
against literal expectations for empty, single-member, ordinary rotation,
signed and unsigned 32-bit boundaries, and uint64 wrap. The wrap case explicitly
expects `first:8001` twice before continuing to `second:8002` and `third:8003`.
Seeding the counter makes these boundary checks deterministic without sleeps or
billions of calls. Keep this existing owner-boundary coverage; no duplicate test
is needed for the documentation addition.

The test was inspected as source; no executed result is claimed here. It does
not establish concurrent membership safety or cluster activation behavior, and
test-source inspection alone does not demonstrate execution on a 32-bit target.
Source review establishes the documented algorithm; native manifest validation
checks metadata, paths, joins and ownership. Independent candidate validation
and ordinary native quality provide separate acceptance evidence.
