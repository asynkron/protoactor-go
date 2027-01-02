# Dead-letter logging budget

Feature **F24** lets an actor application developer see the configured number
of eligible undeliverable-message logs, including the final permitted message,
while suppressing excess payload logs until the budget resets. This is
background Go library behavior with no standalone UI or HTTP routes. The
current story is [F24-US1](user-stories/F24-US1.md); see the
[inventory](README.md).

Reviewed against source on 2027-01-02, including merged change `6a3e1710`
(#1698). This inventory describes existing behavior without changing runtime
code or introducing an architecture decision.

## Logging and reset boundary

1. Configure an ActorSystem with `WithDeadLetterThrottleCount` and
   `WithDeadLetterThrottleInterval`. Defaults are three messages and one second.
2. Send messages to a missing local PID through `RootContext.Send`. The
   dead-letter process publishes a `DeadLetterEvent`; its logging subscriber
   handles the unwrapped payload and sender.
3. For a positive count N and interval, the first N eligible events reach the
   Info-level `[DeadLetter]` logger with `pid`, `message` and `sender` fields.
   `Closing` is the final allowed event and is logged; only `Closed` suppresses
   the payload log. Output still depends on the configured logger's level/handler.
4. The first eligible event starts a one-shot reset timer. After its
   asynchronous reset, a later event has a renewed budget. This is not a fixed
   wall-clock window or a guarantee of reopening at an exact elapsed time.

One throttle is created for the normal dead-letter process in each ActorSystem;
eligible events share that budget across target PIDs. When excess events were
counted, the reset callback emits a separate `[DeadLetter]` summary with a
`throttled` field. The payload budget does not cap that summary log.

`DeadLetterRequestLogging` defaults to true. Setting
`WithDeadLetterRequestLogging(false)` skips logs for events with a sender.
Messages implementing `IgnoreDeadLetterLogging` also skip logging. Both filters
run before the throttle and do not consume its budget. They do not suppress
event publication. When a sender exists, the subscriber sends
`DeadLetterResponse` with the target PID before applying logging filters or
the throttle; log suppression does not turn off that response attempt.

Throttled payload logs are dropped, not buffered or replayed. Recovery restores
the budget for later eligible events; it does not deliver the original messages
to the missing target. Remote delivery guarantees, metrics and a general
throttle API inventory are outside this feature.

## Ownership and entry points

Reuse the `actor-runtime` slice and its published `RootContext.Send` port in
the [backend manifest](backend-entry-points.json). Register the Go configuration
ports `WithDeadLetterThrottleCount`, `WithDeadLetterThrottleInterval` and
`WithDeadLetterRequestLogging` under that owner with the `default` profile.
There are no HTTP routes.

| Source | Responsibility |
| --- | --- |
| [deadletter.go](../../actor/deadletter.go) | Publishes events, attempts sender responses, applies logging filters and accepts both Open and Closing throttle states. |
| [throttler.go](../../actor/throttler.go) | Counts eligible events, identifies the final permitted event and resets the shared budget asynchronously. |
| [config.go](../../actor/config.go) | Defines the default count, interval and request logging flag. |
| [config_opts.go](../../actor/config_opts.go) | Exposes the three reviewed configuration options. |
| [actor_system.go](../../actor/actor_system.go) | Applies configuration and constructs the ActorSystem's dead-letter process. |
| [root_context.go](../../actor/root_context.go) | Provides the public Send entry point. |

## Reviewed evidence and limits

The exact Go declaration
[`TestDeadLetterLogBudget`](../../actor/deadletter_test.go) is direct evidence.
For configured limits one and three, it sends five literal payloads to a
missing local PID and checks captured `message` fields against literal
first-N expectations. It repeats after a reset to prove budget restoration
over two periods. `testing/synctest` controls virtual time and the log recorder
is read under its lock; the test has no wall-clock speed assertion.

The existing regression is retained without adding duplicate tests. Its source
was inspected, not executed in this stage. Nonpositive count/interval values,
summary-log counts, filtering interactions, event/response behavior and
concurrent traffic are not proved by this regression. The filtering and
response boundaries above are source-reviewed claims. Exact wall-clock
reopening is explicitly not guaranteed by the owning throttle.

Native manifest validation checks structure, paths, joins and ownership.
Independent candidate validation and ordinary native quality supply separate
acceptance evidence.
