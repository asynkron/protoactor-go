# Actor instance lifetime

Call `actor.LifetimeContext(ctx)` on an actor turn to obtain the standard Go
`context.Context` for that instance. Pass the returned value to background work.
It is safe for workers to call `Done`, `Err`, `Deadline` and `Value` concurrently.
Keep `actor.Context` and mutable actor fields on the mailbox. See
[the runnable example](lifetime_context_example_test.go) for a worker that exits
when its actor stops.

The runtime creates a fresh lifetime before `Started`, including every restart
at the same PID. A stop or restart request does not interrupt an active turn.
When the mailbox processes `Stop` or `Restart`, it cancels the current lifetime
before delivering `Stopping` or `Restarting`, then requests child shutdown. The
old lifetime stays canceled while children stop. On restart, the replacement
gets a distinct, uncanceled context after child shutdown and before its own
`Started`. Supervision that resumes an instance leaves its lifetime active.

`Stop` retains system-message priority. `Poison` first passes through the user
queue, so preceding user messages still see an active lifetime. `Stopped`
delivery, extension finalization, and watcher/parent notification retain their
existing order. Cancellation signals workers to exit; it does not join them.
Do not block a mailbox waiting for work that needs that mailbox to finish.

`ReenterAfter` uses the same instance identity. It drops a callback if the
registering instance has begun stopping or restarting, including a callback
queued before replacement. The future itself is not canceled. Use the lifetime
to cancel external work and `ReenterAfter` for valid completions that need to
access actor state on the mailbox.

The existing `actor.Context` interface is unchanged. Decorators retain lifetime
access by forwarding their existing `Get` method, including decorators that
only embed `actor.Context`. Obtain the lifetime again on each `Started`; storing
an old lifetime never switches it to the replacement. Nil or custom contexts
without the runtime extension return `context.Background()` and have no lifetime
cancellation. Runtime lifetimes have no deadline or message values. Derive a
context with `context.WithTimeout` or `context.WithValue` for worker-specific
needs, and release any derived cancellation function when that work finishes.
