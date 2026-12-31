# Publish Future completion before recipient execution

A Future must publish its winning result and wake readers before sending to
pending PipeTo recipients. NewSynchronizedDispatcher can run a recipient inline
on the completing goroutine; that recipient may call Result or Wait on the same
Future. Sending before publication creates a circular wait.

Keep result selection, timer cancellation, registry removal and completion
metrics ahead of reader-visible completion. Capture pending continuations under
the completion lock and run recipient and callback code outside that lock.
Preserve the single winning payload, error and reply metadata.

Result and Wait establish result availability, not completion of recipient or
callback processing. Tests that depend on delivery must observe the recipient
explicitly. Protect synchronous reentrancy with a real actor using
NewSynchronizedDispatcher; use a deadline only to bound a hang.

The owning regression is TestFuture_PipeTo_SynchronousRecipientReadsSource in
actor/future_test.go. Envelope isolation, competing replies and metrics have
separate coverage in the actor package.
