# Self-termination wait analyzer (prototype)

An actor cannot finish termination while its `Receive` turn is blocked.
`StopFuture` and `PoisonFuture` resolve when their target terminates, so waiting
on a future for the receiving actor prevents that termination from completing
until the wait returns (the current context futures time out after ten seconds).

From the repository root, run the opt-in check with:

```sh
go run -mod=readonly ./cmd/protoactor-analyzer ./actor/...
```

Pass other package patterns, such as `./cluster/...`, to inspect more packages.
The command uses Go's normal build configuration and includes test files by
default. A diagnostic names the blocking `Wait()` or `Result()` call, its stop
or poison operation, and a nonblocking alternative. The command exits nonzero
when it reports a problem. It does not execute the analyzed actors.

This command is separate from `make lint`; the repository's default revive
policy is unchanged. The analyzer is also available as
`selfterminate.Analyzer` inside this module for use with a `go/analysis` driver.

## Safe replacement

For example, replace this blocking turn:

```go
func (a *worker) Receive(ctx actor.Context) {
    if _, ok := ctx.Message().(shutdown); ok {
        _ = ctx.StopFuture(ctx.Self()).Wait()
    }
}
```

with a stop request followed by a return:

```go
func (a *worker) Receive(ctx actor.Context) {
    if _, ok := ctx.Message().(shutdown); ok {
        ctx.Stop(ctx.Self())
        return
    }
}
```

Use `ctx.Poison(ctx.Self())` and return when queued user messages should be
processed before stopping. If another actor needs completion notification, it
can watch the worker and handle `*actor.Terminated`, or an external caller can
wait on the worker's stop future. Code that needs to run after termination must
be owned outside the terminating actor. No automatic source fix is offered:
removing a wait may require changing its result/error handling or later logic.

## Detection boundary

The check uses resolved Go method objects from
`github.com/asynkron/protoactor-go/actor`, not selector spellings. It examines
methods with the exact actor signature `Receive(actor.Context)` and no results;
import aliases and type aliases of `actor.Context` work. Both the termination
request and `Self()` must be called on that method's unchanged context parameter.

It detects both `Wait()` and `Result()` on both `StopFuture(ctx.Self())` and
`PoisonFuture(ctx.Self())`, directly or through a simple local future. A local
may use `:=`, `var`, or an assignment after a declaration. Its single assignment
must precede the wait in an enclosing block or switch/select case. Shadowed
variables are distinguished by their Go objects. Reassignment anywhere in the
method (including a closure), taking a variable's address, or `goto` flow makes
the local proof inconclusive, so it is skipped. A replaced or address-taken
context parameter is likewise skipped.

Deferred waits still block the turn and are reported. A direct `go future.Wait()`
or `go future.Result()` is asynchronous and is skipped, while synchronous waits
inside a `go` call's arguments are reported. This distinction is detection
behavior, not a recommendation to move actor-context operations to goroutines.

The prototype does not follow PID/context/future aliases, helper functions,
fields, globals, method values/expressions, other context receivers (including
root contexts), custom context interfaces, control-flow initializer statements,
or function-literal bodies (even immediately invoked ones). These are deliberate
false-negative boundaries; silence does not establish that actor code is safe.
Plain `Stop`/`Poison`, futures that are never awaited, other/unproven target PIDs,
waits outside actor `Receive` methods, and unrelated same-named APIs produce no
diagnostic.

## Validation and false positives

Run the analyzer fixtures and the real-package command smoke test with:

```sh
go test ./internal/analysis/selfterminate ./cmd/protoactor-analyzer -count=1 -v
```

The `analysistest` fixtures assert diagnostics for all four direct combinations
and all four local combinations, plus deferred waits and synchronous argument
evaluation. Negative fixtures cover the exclusions above, shadowing, assignment
in only one branch, escaped variables, and reassigned futures/contexts.
`TestActorPackages` runs the documented command against `./actor/...` using the
real library types and records whether it reports unexpected diagnostics. These
tests are included in the root module's ordinary suite; the smoke test does not
run the actors or their test functions.

Canonical native quality (`make quality`, or `.\make.cmd quality` on Windows)
runs the shared `make lint` revive check and uncached full root-module tests,
including these tests. Its service owner provisions or borrows a ready Consul
agent (and the other integration prerequisites); see
[the quality runner guide](../../quality/README.md).

For this implementation handoff, analyzer tests, the documented command,
`make lint`, and `go test ./... -count=1` have not been executed in the agent
session, following native verification ownership. Execution results and the
real-package false-positive assessment are pending the native quality run;
there is no measured false-positive result yet.
