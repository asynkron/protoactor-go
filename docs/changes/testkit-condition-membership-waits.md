# TestKit condition and membership waits

Comparison for fk311 / PR #1217. Go baseline:
`30e362a5340f07d7ca9a47cfc574b08203d292ac`. .NET reference:
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Go outcomes below describe the
change delivered with this document, rather than implying the baseline already
had the repaired behavior.

Pinned .NET sources:

- [Condition helpers (TestKit.cs)](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.TestKit/TestKit.cs)
- [Membership helper (ClusterTestKitExtensions.cs)](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.TestKit/ClusterTestKitExtensions.cs)
- [Condition tests (AwaitConditionAsyncTests.cs)](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.TestKit.Tests/AwaitConditionAsyncTests.cs)

| Behavior | Go source / delivered coverage | .NET source / test | Assessment and outcome |
| --- | --- | --- | --- |
| Immediate match | `testkit/await.go`: AwaitCondition; `TestAwaitConditionImmediateSuccess` | TestKit.cs: AwaitConditionAsync predicate branch; no dedicated immediate-match case in condition tests | Preserve active-context success without an initial polling delay. |
| State change / polling | AwaitCondition; `TestAwaitConditionStateChange` | TestKit.cs: PollInterval and cancellable delay; `Completes_when_condition_met` | Equivalent 20 ms polling intent; Go coverage uses atomic state and explicit readiness instead of delayed unsynchronized writes. |
| Timeout | AwaitCondition; `TestAwaitConditionTimeout` | TestKit.cs: stop time and TimeoutException; `Throws_when_condition_not_met` | Preserve bounded waiting; wrap DeadlineExceeded to support errors.Is. |
| Cancellation | AwaitCondition; `TestAwaitConditionTerminalContext`, `TestAwaitConditionCancellationWhileWaiting` | TestKit.cs: token check and delay; no cancellation case in condition tests | Repair predicate-before-context ordering and preserve Canceled identity. |
| Termination during predicate | AwaitCondition; `TestAwaitConditionCancellationDuringMatch`, `TestAwaitConditionDeadlineDuringMatch` | TestKit.cs checks before evaluation, with no post-evaluation check | Intentional stricter Go precedence: observed termination before or after a callback wins over success. |
| Diagnostics | AwaitCondition; timeout and terminal-context tests | TestKit.cs: optional timeout message; `Throws_with_custom_message` | Retain custom prefix and duration detail, append wrapped cause. Cancellation uses a cancellation diagnostic. |
| Member lookup | `testkit/cluster_helpers.go`: ExpectMemberToExist; `TestExpectMemberToExist` | ClusterTestKitExtensions.cs: ExpectMemberToExist, ContainsMemberId | Preserve requested-ID lookup, 10 s default and member diagnostic; Go keeps its minimal interface and Background delegation. |

## Compatibility and inventory limits

Public Go signatures are unchanged. Nonpositive timeouts retain Go's existing
defaults: 1 s for condition waits and 10 s for member waits. .NET takes explicit
condition durations and nullable membership durations; its zero/negative duration
behavior is not ported. An earlier parent context deadline still limits Go waits.
Returned text now includes the context cause; consumers should use `errors.Is`
for classification rather than exact full-message equality.

Go predicates run synchronously. A blocked callback must return before the
helper can return; no goroutine is added to simulate interruption.
`AwaitConditionAsync` remains a blocking Background wrapper. .NET's task-valued
predicate overloads and topology-consensus helper have no direct counterpart in
this bounded Go change. Membership cancellation is not added: the existing Go
signature and .NET member helper both omit caller cancellation.

The pinned .NET TestKit test project contains three source files. Inspection of
AwaitConditionAsyncTests.cs, ProbeMiddlewareTests.cs and TestProbeAsyncTests.cs
finds only the three condition cases named above, with no member-wait or token
case. Within `src/Proto.TestKit`, the other direct condition-helper consumer is
`TestMailboxStats.WaitForResetAsync` (TestMailboxStats.cs); the two cluster helpers
also delegate to it. This is a bounded library/test-project inventory, not a
claim of exhaustive call-site coverage throughout the .NET repository.

The former Go success test consumed a fixed boolean sequence; explicit state
transition coverage now protects the observable contract. The member test's
actor-system, cluster and remoting setup was removed because it tested a lookup
adapter through unrelated infrastructure. A controlled ID map now proves present
and missing IDs, default compatibility and deadline diagnostics at the helper
boundary. Poll counts and elapsed-speed thresholds are not asserted.

## Verification ownership

Native `run-quality` owns acceptance through `.\make.cmd quality`:
repository lint, uncached race coverage including TestKit, and the uncached full
root-module suite. The quality runner owns Consul and other service readiness.
Formatting and `git diff --check` are local source hygiene only; no lint, tests,
typecheck or quality command was run in the build-agent session. Native results
must establish the requested lint, `go test -race ./testkit -count=1` and
full-suite-with-Consul outcomes; their execution status is pending at handoff.
