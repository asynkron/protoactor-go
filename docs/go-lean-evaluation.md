# Go-Lean evaluation for Proto.Actor

Evaluated source: [frederik-jatzkowski/go-lean](https://github.com/frederik-jatzkowski/go-lean/tree/444179bff6e300b5ff0e8667b0d597823255d369),
revision `444179bff6e300b5ff0e8667b0d597823255d369`, inspected on 2026-12-23
for fk51. Proto.Actor source baseline: `c017ca52c9e1eb538feb2b793b40499a28b01058`.

## Recommendation

Do not adopt Go-Lean for the existing `actor.Behavior` implementation. Its
representation and mutation are outside the supported language. An isolated
immutable decision core could be useful for a future actor protocol with
substantial transition invariants, provided that production actually calls that
core. A separately proved copy of today's stack would leave the interesting
implementation correspondence unproved and adds little over its public contract
tests. This is an evaluation recommendation, not an architecture change or a
claim that Go-Lean is unsound. No Go-Lean dependency, tool registration, generated
model, or Lean requirement is added to ordinary Proto.Actor builds.

Native example trials succeeded: the verifier independently checked 1 quickstart,
7 imported-clamp and 10 grid-game theorems at the pinned upstream revision with
Lean 4.36.0. These results demonstrate working checks for immutable example
models and support considering the same approach for a real pure transition
core. They do not remove Behavior's language-subset and correspondence barriers,
so the recommendation against direct adoption remains. This evaluation does not
measure proof-authoring effort, execution speed, or general tool reliability.
Revisit adoption when a production transition core warrants extraction
independently of the proof tool.

## Tool and language boundary

The pinned [quickstart](https://github.com/frederik-jatzkowski/go-lean/blob/444179bff6e300b5ff0e8667b0d597823255d369/docs/quickstart.md)
requires Go 1.26 or later and Elan with Lean and Lake on PATH. Setup creates a
Lean 4.36.0 pin when none exists. The inspected upstream `lean-toolchain` is
`leanprover/lean4:v4.36.0`. Setup preserves an existing pin, so an arbitrary older
Lean installation is not evidence that these examples will work.

The [supported subset](https://github.com/frederik-jatzkowski/go-lean/blob/444179bff6e300b5ff0e8667b0d597823255d369/docs/supported-go.md)
includes immutable value structs, scalar values, branching, concrete value
methods, curated persistent collections, and named folds or suitably decreasing
recursion. Fixed-width arithmetic wraps; `int` follows the target width. Raw
slices/maps, pointers, interfaces, stored function values, reassignment, ordinary
loops, and pointer receivers are outside the subset. A modeled package is
checked in its entirety, including unused private production declarations;
annotating a single method does not isolate it from the rest of `actor`.

The [verification workflow](https://github.com/frederik-jatzkowski/go-lean/blob/444179bff6e300b5ff0e8667b0d597823255d369/docs/verification.md)
translates Go and law directives, preserves handwritten proof companions, and
checks theorem types and axiom dependencies. Generated scaffolds with `sorry`
are not completed proofs. Lean checks the generated model. Applying the theorem
to Go still trusts the translator, the stated preconditions, and any abstract
dependency contracts. A theorem about handler IDs additionally needs a justified
relationship between IDs and real receive functions. It does not establish
mailbox ordering, race freedom, scheduling, supervision, transport delivery, or
distributed-system correctness.

## Example trials and reproducibility

The upstream repository was cloned and its HEAD resolved to the revision above.
Its quickstart, supported-Go guide, verification guide, module/toolchain files,
and [grid-game walkthrough](https://github.com/frederik-jatzkowski/go-lean/blob/444179bff6e300b5ff0e8667b0d597823255d369/examples/proven/grid_game/README.md)
were read. During the first Build stage, Windows command discovery found
`go.exe` and `make.exe`, but no
`elan`, `lean`, `lake`, or `consul` on PATH. This is a PATH observation, not a
claim that those programs are absent everywhere on the host.

| Trial | Intended observation | Latest completed native outcome |
| --- | --- | --- |
| Clamp quickstart | Ordered bounds contain the result | Passed: 1 independently checked theorem |
| Imported clamp | Reuse a dependency theorem | Passed: 7 independently checked theorems |
| Grid-game model | Safety across arbitrary finite move histories | Passed: 10 independently checked theorems |
| Grid-game wall challenge | Opening `(5,1)` gives a bounded-mode winning trace of six right moves and invalidates the original laws | Upstream-described counterexample only; neither mutation nor interactive trial run |

### Retained native execution

Run `ed1071e5-5f37-496f-86f4-7613423ffdca-build-dns5juevdr20-quality`
passed for candidate `e4c63c988b70ebe3e136630699f0bd1303785ee9` and base
`68a8c06cd8813c367ccd643c4de14dc3f392eae5`. Its example receipt identifies
upstream `444179bff6e300b5ff0e8667b0d597823255d369` and Lean `4.36.0`,
with `quickstart: 1`, `imported_clamp: 7`, and `grid_game: 10`. These counts
are independently checked theorems for the three example models. The same run
retained 497 Go tests passed, zero failed and two skipped, with parser status
`ok` and quality outcome `passed`.

The model theorem results, the public Behavior regression coverage in the Go
suite, and runtime guarantees are distinct evidence boundaries. No theorem in
this receipt proves Behavior, actor scheduling, transport, or distributed
correctness. The grid results apply to the pinned original model, not to the
unrun wall challenge or an interactive driver trial. These observations belong
to the original candidate and base above; they are not a passing receipt for
later documentation revisions.

Historical interruption: earlier run
`ab30d763-b99e-43f4-972d-5dbb8edf0380-build-dns4ig4xj8q8-quality` on
candidate `4d7dd90665a2d404c7f61fedc545da8e4e9956e9` and the same base
stopped during imported clamp with `context deadline exceeded` and incomplete
example evidence. It established no theorem failure. The completed run above
supersedes that incomplete outcome; the timeout is not the current trial result.

### Native verification request

Build sessions may not execute builds or theorem checks. The initially missing
native operation is now available as the closed `go-lean-example-execution`
recipe. After ordinary
quality, it checks the clamp quickstart, imported clamp and grid model at the
upstream revision above with Lean 4.36.0. Request it without commands, revisions,
paths, toolchain overrides or other selectors:

```json
{"verification":{"profile":"run-quality","recipe":"go-lean-example-execution","target_stage":"review"}}
```

Only the verifier's returned evidence can establish which trials executed and
their outcomes. No diagnostic run or static source proof substitutes for Lean
execution, and checking these examples does not prove Proto.Actor's runtime.

To reproduce outside this restricted build session, use an isolated directory
and the exact revision, rather than registering a tool in Proto.Actor's module:

```powershell
git clone https://github.com/frederik-jatzkowski/go-lean.git go-lean-evaluation
Set-Location go-lean-evaluation
git checkout --detach 444179bff6e300b5ff0e8667b0d597823255d369
git rev-parse HEAD
go version
elan --version
lean --version
lake --version
go run ./cmd/go-lean setup
go run ./cmd/go-lean doctor
go run ./cmd/go-lean verify ./examples/proven/clamp_import
go run ./cmd/go-lean verify ./examples/proven/grid_game/model
```

Install Elan using its upstream instructions first; keep the checked-out
toolchain pin. For the standalone clamp quickstart, follow the linked guide in
a separate module, replacing its `@latest` tool version with the exact revision
above. Read the generated law and finish its proof companion before `verify`.
The interactive grid driver is:

```powershell
go run ./examples/proven/grid_game/cmd/grid-game -wrap
```

It needs terminal input and is separate from checking the model. For the
optional wall challenge, use a separate disposable copy, change only the
documented cell, and retain both the counterexample and verification outcome.
The native recipe covers the three example checks named above; it does not
establish an interactive or mutated-board trial. These shell commands are manual
reproduction instructions, not a source-state proof script. Task acceptance
execution belongs to the native recipe.

## Bounded Behavior applicability experiment

Live source inspection confirms the same implementation at the current task
base as in Investigation: `Behavior` is a slice of `ReceiveFunc`, its operations
use pointer receivers, and `Receive` invokes a stored function through `Context`.
`Become` clears and pushes, `BecomeStacked` pushes, and `UnbecomeStacked` pops.
All of these operations encounter excluded language features. Direct translation
is rejected as a candidate on this source/subset comparison; no translator error
or successful translation is claimed.

An abstract specification could represent handlers as a sequence `S` of IDs:

| Public operation | Independently stated observation |
| --- | --- |
| Replace with `h` | The only remaining handler is `h`; popping it cannot reveal an older handler |
| Stack `h` | The next receive invokes `h` exactly once; popping restores the previous top |
| Pop empty | The state remains empty and the operation returns normally |
| Receive | Invoke only the most recently retained handler; an empty stack invokes none and logs an error |
| Zero value | Has the same transition observations as a newly constructed empty Behavior |

For example, the trace `replace A; stack B; stack C; pop; pop` must observe
`A, B, C, B, A`. Continuing with `stack B; replace C; pop` must observe
`B, C, empty`, not resurrect `A` or `B`. These observations specify user-visible
dispatch independently of a slice implementation or a proposed Lean model.
No executable abstract model is retained: proving a separate ID sequence while
production keeps the function slice would not close the correspondence gap.
The grid-game design offers a better future pattern: the actual runtime driver
calls the same immutable `Step` whose histories are covered by `Replay` laws.

`actor/behavior_contract_test.go` records the fixed mixed trace at the public
Behavior boundary, for both zero-value and constructor initialization. Handlers
record invocations directly. Its context stub supplies only logging and PID
access for empty receives; it implements no stack behavior. There are no sleeps,
timing assertions, generated expectations, or private stack assertions. This is
ordinary Go regression coverage included in the passing native Go suite cited
above, not formal proof.
The existing actor-delivery replacement test remains as integration coverage.

The old private len/push/clear/peek/pop tests are replaced by this stronger public
dispatch contract. `TestActorCanPopBehavior` and its duplicate constructor are
removed because no handler processed `PopBehaviorMessage`: the test only
repeated the replacement scenario and could pass with a broken pop operation.
The new trace observes real pops, replacement discarding older handlers, repeated
empty pops, and reuse after draining.

## Delivery and remaining evidence

Production changes add API comments and improve local handler/length names;
the operations and public API remain the same. A bounded naming scan covered
`actor`, `remote`, `cluster`, and `testkit`; the relevant fixes are confined to
Behavior. This recommendation introduces no durable architecture or policy
change, so no ADR is created.

Later commits added `make.cmd quality` and the Makefile `quality` target, then
expanded the gate; the Investigation's missing-entry-point observation and the
first Build's short-only gate description no longer apply. Both entry points
delegate to `internal/quality`, which now runs pinned Revive lint, uncached full
root-module tests with vet, and short tests with vet in three benchmark modules.
It prepares required Consul, etcd and ZooKeeper services through the existing
quality owner. See [canonical quality](../internal/quality/README.md) for service
handling and remaining environment-based skips.

The repository's lint and full-test requirements, including Consul-dependent
suites, remain requirements. Native verification uses `.\make.cmd quality` on
Windows followed by the `go-lean-example-execution` recipe. The completed native
run cited above supplies the observed quality and example results for its
original candidate. No tests, lint, builds or Lean checks were run in this agent
session. This documentation correction is a changed candidate and requests fresh
native quality and example verification; its result must not be inferred from
the earlier pass. The wall challenge remains unrun, and no Proto.Actor runtime
formal-verification claim is made.
