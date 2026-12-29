# Give auxiliary HTTP listeners an explicit handler

Metrics and other auxiliary listeners must receive their own HTTP handler.
Do not register their routes on `http.DefaultServeMux` or start their servers
with a nil handler: global registration can conflict with application routes,
and a nil handler exposes those application routes on the auxiliary listener.

Keep the listener's existing route and address contracts. Protect isolation
with in-memory HTTP requests against the production handler while application
root and application-only routes are registered. Restore process-wide HTTP
and telemetry state during test cleanup; avoid fixed listening ports and sleeps.
