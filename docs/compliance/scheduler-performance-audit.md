# Scheduler performance audit (fk58)

## Contract and scope

This bounded audit follows fk50 and the installed fk49 Performance requirement,
`manual/fk49`: assess CPU and memory for core framework changes and avoid core
performance degradation. Task labels are `compliance` and `go`.

Inspected production, tests and example:

- `scheduler/timer.go`
- `scheduler/timer_test.go`
- `scheduler/timer_example_test.go`

`actor/context.go`, `Makefile`, `make.cmd`, `go.mod`,
`docs/compliance/performance-audit-plan.md` and `internal/quality/main.go` were read
only as delivery-contract and verification context. Other fk50 audit owners'
runtime implementations and installed compliance state are outside this audit.
No protocol definitions, generated files or benchmarks exist in `scheduler/`.

## Findings and repairs

The original repeating callback called delivery and then unconditionally reset
its timer. Cancellation during delivery could stop an already fired timer, after
which delivery reset it. The next interval retained the callback captures and
woke once to observe cancellation. This was a resource-lifecycle defect, not
evidence of endless repeated message delivery.

The repeating timer now owns a mutex protecting initialization, callback admission,
cancellation and rearm. Cancellation and rearm are serialized: if cancellation
wins, rearm is skipped; if rearm wins, cancellation stops the armed timer. The
same mutex publishes the timer to an immediate callback, replacing the startup
`runtime.Gosched` spin. Delivery runs outside the mutex. Cancellation may be
called from delivery and does not join an already admitted callback. Repeated
cancellation is safe. A queued actor message cannot be recalled.

Public scheduler signatures, sender override, PID/message identity and Send versus
Request dispatch are preserved. Repetition still uses a fixed delay after the
supplied sender returns, rather than a fixed-rate ticker. A sender's asynchronous
actor mailbox processing is outside that interval. One-shot scheduling continues
to use `time.AfterFunc` directly. Exported comments now describe the supplied
sender and cancellation semantics accurately.

The task base advanced from Investigation's `fd022e45` to `cde86f33`. The later
source already guarded the example against extra queued messages and awaited
`StopFuture` for its actor. Those fixes were retained; this task does not claim
them as new work. The example's global actor system is now local to its invocation.

## CPU, memory and lifecycle assessment

Source facts:

- One-shot scheduling creates one runtime timer and a delivery closure. Stop does
  not wait for a callback that has already started.
- Repeating scheduling creates one runtime timer and reuses it with Reset. It
  owns one small synchronization/state object, a callback closure and a returned
  cancellation method value. There is no permanent scheduler goroutine, ticker,
  polling loop, timer allocation per repeat or additional dependency.
- Each admitted repeat performs a short admission critical section, delivery and
  a short conditional-rearm critical section. Cancellation uses a short critical
  section and stops the timer once. No scheduler lock spans user delivery.
- Runtime AfterFunc callbacks run in runtime-started goroutines. The next interval
  is armed after delivery completes, preserving serialized delivery. An admitted
  callback can finish after cancellation; cancellation prevents subsequent rearm.
- Stopping an armed timer removes its future wakeup. After an in-flight callback
  returns, cancellation no longer leaves an interval armed. Runtime timer roots
  therefore no longer retain that cancelled schedule until a stray interval.
  Retaining the CancelFunc can still retain its timer, callback, sender, PID and
  message. This repair does not promise immediate garbage collection or that
  cancellation frees objects still referenced by callers or actor mailboxes.

The expected benefit is removing startup spinning and the cancelled interval's
retention/wakeup. The tradeoff is mutex work in place of atomics and a branch on
rearm. These are source-based expectations, not measured speed or allocation
improvements. Mutex contention, exact allocations, CPU cost under high schedule
volume and garbage-collection timing have not been measured. No global or
quantified no-degradation guarantee is established. The bounded repair avoids
per-repeat allocations and permanent goroutines by construction; profiling or a
representative benchmark is warranted if workloads show timer contention or
regression. No arbitrary performance threshold is introduced.

## Behavioral evidence and test value

The replaced tests combined 3ms timeout silence with actor mailbox counts and
cancelled only after the receiving actor had observed enough messages. Later
virtual-time wrapping reduced machine-load sensitivity but still coupled
cancellation to mailbox progress and could not detect the retained interval.
That helper and its eight legacy cases were replaced, rather than duplicated.

`TestNewTimerScheduler` observes the scheduler's actual SenderContext boundary
using a recorder, without implementing scheduling inside the recorder. It checks
all four public delivery methods, both constructor/override senders, dispatch and
PID/message identity, initial deadlines, repeats, one-shot non-repetition and
cancellation before and after firing. Virtual deadlines are semantic timer inputs,
not wall-clock pass/fail thresholds. `synctest.Wait` establishes callback completion
before assertions.

`TestRepeatingTimerCancellationDuringDelivery` explicitly blocks an immediate
callback, cancels either concurrently or inside that callback, and then lets it
finish. It observes the owned runtime timer through the standard Timer.Stop result:
a cancelled schedule must have no armed interval left to stop. This resource
assertion detects the original rearm defect without sleeps, callback-count guesses,
private state-flag assertions, fake Reset counts or a production timer-factory hook.
It also protects idempotence and cancellation that does not join delivery.

`TestRepeatingTimerFixedDelay` holds a callback across multiple virtual intervals
and verifies serialized delivery and the next deadline relative to callback
completion. The external-package example remains real actor-delivery coverage,
caps printed messages already queued at cancellation, and waits for actor cleanup.

These are authored regression cases, not executed results. No test, build,
typecheck, lint, benchmark or canonical quality command was run in this Build
session. Formatting and `git diff --check` are separate source hygiene only.
There are no required standalone static proof declarations or helper scripts for
this task. Behavioral execution belongs to the native verifier.

A live scoped QuickDup scan inspected the one production Go file (tests are
excluded by that engine) and reported the existing Send/Request wrapper symmetry.
Those short wrappers are intentionally retained: they make dispatch explicit
without an extra function-selection abstraction. This is bounded duplicate
inspection, not evidence about excluded tests or the rest of the repository.

## Instrumentation and architecture

The scheduler owns no spans, metrics or logs. It delegates delivery through the
supplied SenderContext. There is no scheduler error-return path that requires
new error logging. Per-tick logs or spans would add hot-path overhead and volume;
no useful diagnostic requirement here justifies them. Meaningful future measures,
if an operational need appears, would be active schedules or delivery lateness
with defined lifecycle/clock semantics and bounded labels. No vanity counters,
PID/message labels or per-tick telemetry are added. Cross-cutting instrumentation
and transport/data-access logging remain with the fk50 instrumentation/support
audit owner.

No C4 architecture-view update or ADR is needed: the repair changes internal
timer ownership/synchronization within the same scheduler package, preserving
public interfaces, delivery boundaries, dependencies and deployment topology.
The general cancellation/rearm prevention rule is recorded in
`docs/rules/timer-cancellation.md`.

## Native verification and limits

The current Makefile has `quality`, which runs `internal/quality`. Its source
invokes short tests with vet across root-module `./...`, including `scheduler`.
The current Windows `make.cmd quality` delegates to that same runner.
Investigation's observations that quality and the Windows wrapper were missing
are superseded by this later source. The legacy test/lint PACKAGES filter still
excludes scheduler; it is not evidence of scheduler coverage. The fk50 plan assigns
cross-cutting harness/lint/integration coverage gaps to fk63.

Request ordinary native `run-quality` targeting review and inspect retained results
for scheduler tests and the example. Canonical execution and outcome are pending.
The gate's short-test/vet scope does not establish full non-short integration,
race-detector, revive-lint, nested-module or benchmark coverage. Scheduler's new
cases need no Consul or external service. Consul and other service availability,
and service-dependent tests elsewhere, were not observed in this session. No
unsupported recipe or extra agent-run test command is substituted for native
verification.
