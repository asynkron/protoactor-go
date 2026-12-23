# Event subscription and stream performance audit (fk59)

## Contract and bounded conclusion

Requirement: installed compliance template **fk49 / Performance / manual/fk49**,
triggered by fk50. Proto.Actor is performance critical; core changes require CPU
and memory investigation and must avoid performance degradation. The task retains
the required `compliance` and `go` labels. This report, the committed behavioral
coverage and ordinary native quality are the expected evidence.

The entire implementation scope is `eventstream/` and `stream/`. The inspected
base is `9e0cfba1f9d1625985b497786ad860be5b029d23`; these directories were unchanged
from Investigation's `fd022e45e73b2fb5652b0363ab89e1523f5ac520`. The source review
confirms two lifecycle defects: paused subscriptions were retained by Unsubscribe,
and stream Close could close an actor's output while its send was still pending.
Both are repaired without changing constructors, PID/C signatures, normal ordered
delivery, filtering, unbuffered backpressure or publish snapshot semantics.

This is a source-backed CPU/memory/lifecycle assessment, not measured throughput,
allocation counts, contention, or a global no-degradation guarantee. No tests,
lint, benchmarks, builds or typechecks ran in the agent session. The new
cancellation check and joined shutdown have real costs identified below; their
workload impact remains unmeasured. No speculative snapshot pooling, new buffers,
telemetry or neighboring runtime changes were justified.

## CPU, synchronization and memory

| Surface and exact source | Observed work / lifetime | Disposition and limits |
| --- | --- | --- |
| Registration: `eventstream/eventstream.go`, Subscribe / SubscribeWithPredicate / subscribe | One subscription object captures the handler and predicate. A write lock protects append, registration index and count. Append is amortized O(1), with occasional backing-slice allocation/copy. Predicate initialization precedes publication under the lock. | No registration algorithm change. Subscriptions and captured application data intentionally remain owned until removal. A pause is reversible and still counts in Length. |
| Removal: the same file, Unsubscribe / Subscription.Deactivate / Activate | The old active-flag and successful-CAS gates skipped removal after a pause, retaining the subscription and captures. Removal now checks stream ownership and index membership under the write lock regardless of active state, deactivates, swap-removes, repairs the survivor index, clears the vacated pointer and drops empty storage. | O(1) removal, no new allocation or lock. Removing an inactive entry now performs the necessary cleanup work. Nil, foreign and repeated removal are harmless; activating an already removed handle cannot re-register it. A caller retaining the handle still owns its callbacks; removal does not mutate callback data needed by existing snapshots. |
| Publishing: the same file, Publish / Length / Subscription.IsActive | Length takes a read lock; Publish separately takes a read lock to scan registered entries and snapshot active pointers. Each publish performs O(n) scanning plus predicate/handler work for active entries, with a pointer slice sized from the registration count. Growth between count and scan can cause append growth. Paused registrations contribute scan/capacity cost. Each concurrent publisher owns its own snapshot. | Snapshot allocation and both read-lock acquisitions are unchanged. Reusing shared mutable storage would compromise reentrancy/concurrency; there is no measured reason to add pooling. Long predicates/handlers block the publishing caller and retain that snapshot, not the subscription lock. Callback work can dominate fan-out cost; concurrent publishers may invoke a callback concurrently, so callback synchronization belongs to its owner. |
| Delivery: `stream/typed.go`, NewTypedStream; `stream/untyped.go`, NewUntypedStream | One actor and unbuffered output per stream. The type switch excludes AutoReceiveMessage/SystemMessage before matching T or forwarding an untyped payload. The actor serializes normal sends, preserving accepted-message order. A stalled receiver blocks the actor callback; actor Send remains asynchronous and its default mailbox can accumulate payloads. | Delivery now selects between sending and a cancellation channel. This adds a second select arm / cancellation check to each accepted message, but no explicit per-message allocation, new buffer, goroutine or timer. Compiler allocations and throughput impact are unmeasured. Channel backpressure does not bound mailbox memory; this change does not claim otherwise. |
| Shutdown: both stream Close methods and `stream/shutdown.go`, stopStream | sync.Once serializes cancellation, termination join and output closure. Cancellation releases a blocked send even without a receiver. The native Watch/Stop protocol uses one resolved Process and a negative-timeout native Future; the stream waits for termination before closing output. The timeout is deliberately disabled because expiration would not establish producer completion. | One extra cancellation channel and Once per stream. Shutdown creates the native future/condition, registry entry, watch/termination messages and watcher bookkeeping; the future releases its registration on completion. No shutdown timer or helper goroutine is added. Repeated callers wait for the same completed close instead of posting more stop requests. Pending messages may be discarded, and a concurrent receive may finish during shutdown. After Close returns the output is closed and the stream actor registration is removed. |

The native actor runtime owns mailbox draining, dead letters, PID process caches
and scheduler cleanup. A retained stream/PID can still retain actor-system or
cached process references; termination is not a promise of immediate GC or that
every queued reference has already been reclaimed. These are context observations,
not neighboring implementation changes. Unbounded input rates, retained handles,
slow callbacks and slow consumers remain practical resource ceilings.

The shutdown join assumes the framework's ordinary actor lifecycle protocol.
Custom spawn/receiver middleware that blocks indefinitely, suppresses stop/watch
processing or replaces the process can prevent termination; Close does not turn
that failure into a claim of safe channel closure. Close must be called outside
the backing actor's own callback/middleware, since it waits for that actor.

## Behavior, tests and benchmark evidence

- Eventstream public-boundary cases now cover pause/resume, removing a paused
  middle/swap survivor/final registration, safe nil/foreign/repeated removal and
  concurrent pause/removal without evicting a survivor. The reentrant publish case
  removes a subscription from an earlier callback: its outer snapshot still
  delivers, while a nested publish excludes it. This also protects callbacks
  outside the subscription lock without freezing private storage layout.
- Repaired the concurrent predicate case because it could previously pass with
  zero deliveries. A subscriber installed before publishing must receive all 100
  even events while other filtered subscribers are registered concurrently;
  rejected-event checks and post-removal Length remain. No test was deleted.
- Reworked the two stream delivery cases to share public-API assertions and
  clean up their actors and actor systems. They check order, typed rejection,
  mixed untyped delivery, and lifecycle/system filtering even for T=interface{}.
  The former unnecessary sender goroutines and missing cleanup are removed.
- Both stream variants exercise idle close, pending delivery with no consumer
  and queued messages, concurrent sending/receiving and close, repeated/concurrent
  Close, and Close after an externally completed stop. Middleware only signals
  entry/return around the real actor receiver; it does not simulate delivery or
  shutdown. Participants join before checking output closure and registry absence.
  A public supervision-event observer rejects failures that actor recovery could
  otherwise hide, including a send-on-closed-channel panic.
  Five-second deadlines guard hangs, with no product-speed assertion or sleeps.
- Existing `BenchmarkEventStream` is retained as a combined ten-subscriber
  subscribe/publish/unsubscribe workload; its test-only event type is now private.
  It does not isolate publish allocations or subscriber scaling. New
  `BenchmarkEventStreamPublish` registers outside timing and reports allocations
  for 0/1/10/100/1000 subscribers, with and without a passing predicate. It is an
  isolated synchronous fan-out workload, not concurrent contention, realistic
  callback cost or stream throughput evidence. Neither benchmark ran here; no
  threshold or comparison result is invented.

A live scoped QuickDup scan inspected five production Go files (tests excluded)
and returned two families in the existing typed/untyped stream implementations.
The native termination join is shared in shutdown.go and behavior scenarios share
one test helper. The small public stream variants intentionally retain their
existing layouts and distinct type switches rather than adding wrappers or a
channel-forwarding adapter merely to deduplicate them.

## Instrumentation, architecture and runtime

The scoped packages own no spans, metric instruments or log emission. They add
no per-event logging or vanity telemetry. Normal delivery needs no new log site;
predicate/handler behavior belongs to callers. Native actor lifecycle, future and
dead-letter instrumentation remains owned by the actor runtime. The shutdown
future participates in its existing enabled future-start/completion counters;
its work is actual termination synchronization, not a new metric. Span propagation,
instrument/provider behavior, export delivery and cross-cutting logging review
remain with fk61, the instrumentation/support owner. No service/export acceptance
is claimed here.

No C4 view update or ADR is needed: these internal lifecycle repairs preserve
component boundaries, dependencies, public message APIs and normal backpressure.
The general prevention rule is recorded in
[Stream lifecycle](../rules/stream-lifecycle.md), alongside the existing
[pointer container lifetime rule](../rules/pointer-container-lifetimes.md).
No separate Faktorial Runtime Notes section was present. The task's native
verification ownership, Windows instructions and bounded ownership were applied;
there are no deferred runtime-note requirements. Naming/comment improvements
remain in scope (last index, private benchmark event, accurate touched API
comments); actor/remote/cluster/testkit naming cleanup belongs to their fk50 owners.
Installed fk49 compliance state and required labels are unchanged.

## Exact inspected inventory and verification limits

All in-scope files, including the new implementation/test helper, were reviewed:

```text
eventstream/doc.go
eventstream/eventstream.go
eventstream/eventstream_example_subscribe_test.go
eventstream/eventstream_safety_test.go
eventstream/eventstream_test.go
stream/shutdown.go
stream/stream_test.go
stream/typed.go
stream/typed_test.go
stream/untyped.go
stream/untyped_test.go
```

There are no protocol or generated files in these two directories. Context-only
reads: AGENTS.md at its frozen instruction revision, go.mod, Makefile,
internal/quality/main.go, actor/actor_context.go (delivery and stop/watch paths),
actor/actor_process.go, actor/actor_system.go (Shutdown), actor/future.go,
actor/process.go, actor/process_registry.go, actor/messages.go, actor/message.go,
actor/props.go, actor/props_opts.go, actor/middleware_chain.go,
actor/root_context.go, actor/supervision_event.go, actor/strategy_one_for_one.go,
docs/compliance/performance-audit-plan.md,
docs/compliance/fk52-actor-performance.md and docs/rules/pointer-container-lifetimes.md.
The rules README was absent; no guessed index was edited.

Request ordinary native `run-quality` targeting review after commit. Root
make.cmd and Makefile quality exist at this base, superseding Investigation's
missing-entrypoint observation. Source inspection shows quality runs root-module
short tests with vet=all, not benchmarks, revive lint or full service-dependent
tests. Repository instructions still require lint and all tests and identify
Consul for cluster/remote/persistence/scheduler integration. Full-suite/lint,
race-detector, benchmark and service availability evidence remain unverified;
do not infer them from an ordinary quality pass. Those root harness coverage
gaps belong to fk63 in the parent plan, not this implementation scope.

No custom static proof script is required by this task, and no dynamic test is
relabelled as a static proof. Local checks are formatting and git diff --check;
all execution verdicts remain with the native verifier. Review should assess
both the lifecycle behavior and the bounded, unmeasured performance conclusions.
