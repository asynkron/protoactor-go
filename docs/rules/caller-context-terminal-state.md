# Observe caller context state before accepting success

A wait helper that derives a timeout context must retain the caller context.
Check both contexts before invoking a synchronous predicate and before accepting
its successful result. Capture the observed error and wrap it so `errors.Is`
continues to identify cancellation or deadline expiry.

Go publishes a parent's terminal state before propagating cancellation to its
children. A predicate that observes the caller's `Done` channel can therefore
return while the derived context still reports no error. Checking only the
derived context can incorrectly accept success.

Protect this boundary with controlled cancellation propagation rather than
assuming scheduler order. `testkit/await_test.go` holds the parent's cancellation
callback until `AwaitCondition` returns, covering both cancellation and deadline
expiry with default and custom diagnostics. Conditions remain synchronous;
cancellation cannot interrupt a predicate that does not return.
