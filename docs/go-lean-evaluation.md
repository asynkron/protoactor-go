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

Example theorem execution remains unavailable in this evaluation. The
recommendation rests on the documented language boundary and inspected source;
it is not a measured assessment of proof effort, execution speed, or tool
reliability. Revisit it after successful example trials and when a real pure
transition core warrants extraction independently of the proof tool.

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
were read. Windows command discovery found `go.exe` and `make.exe`, but no
`elan`, `lean`, `lake`, or `consul` on PATH. This is a PATH observation, not a
claim that those programs are absent everywhere on the host.

| Trial | Intended observation | Actual outcome in this build |
| --- | --- | --- |
| Clamp quickstart | Ordered bounds contain the result | Source inspected; generation and theorem checking not run |
| Imported clamp | Reuse a dependency theorem | Documented command retained below; not run |
| Grid-game model | Safety across arbitrary finite move histories | Step/Replay and proof strategy inspected; verification not run |
| Grid-game wall challenge | Opening `(5,1)` gives a bounded-mode winning trace of six right moves and invalidates the original laws | Upstream-described counterexample only; neither mutation nor interactive trial run |

These are unavailable executable trials, **not passing or failing examples**.
Build sessions may not execute builds or theorem checks. The current native
verification schema offers ordinary repository quality and several unrelated
closed recipes; none runs Go-Lean examples. Installing Elan alone would not
provide the missing verifier operation. No diagnostic run or static source proof
was substituted for Lean execution.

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
The interactive grid driver is `go run ./examples/proven/grid_game/cmd/grid-game
-wrap`; it needs terminal input and is separate from checking the model. For the
wall challenge, use a separate disposable copy, change only the documented cell,
and retain both the counterexample and verification outcome. An authorized
native example-execution capability is needed before these commands can supply
task acceptance evidence. The commands here are reproduction instructions, not
an invented verifier recipe or a source-state proof script.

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
ordinary Go regression coverage, pending native execution, not formal proof.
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

Later commits already added `make.cmd quality` and the Makefile `quality` target;
the Investigation's missing-entry-point observation no longer applies. Both
delegate to `internal/quality`, whose current source runs all root-module
packages with short-mode tests and vet enabled. It does not run the Makefile's
Revive lint target or establish execution of tests skipped in short mode.
The repository's lint and full-test requirements, including Consul-dependent
suites, remain requirements; no such run is claimed here. The native owner is
responsible for canonical quality execution using `.\make.cmd quality` on Windows.
Its result must retain any lint, full-suite, or service-dependent coverage gaps.
Ordinary quality does not execute the upstream Lean examples. Executable
example evaluation and any formal-verification claim remain outstanding.
