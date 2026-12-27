# Classify message semantics from the payload

When actor behavior depends on a payload marker such as
`NotInfluenceReceiveTimeout`, use the existing envelope-unwrapping helper before
checking the marker. Transport wrapping, including `RequestFuture`, must not
change the payload's inactivity semantics. Keep the original message or envelope
for dispatch so middleware and actors retain headers and sender information.

Protect timeout changes with synchronized mailbox callback coverage: pause an
expired callback before enqueue, process marked or ordinary traffic, then release
it and observe delivery. Use completion barriers rather than sleeps or elapsed
time assertions. `actor/receive_timeout_test.go` covers this boundary, alongside
cancel, rearm, stale-tick rejection and once-only delivery.
