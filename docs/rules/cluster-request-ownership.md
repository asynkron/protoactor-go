# Preserve cluster request ownership

Treat identity and kind as separate arbitrary strings in private caches. A
delimiter alone cannot encode that pair. Keep internal encoding independent of
public placement keys and wire formats. Invalidation based on a previously
observed PID must conditionally remove that value, including when a buffered
member-eviction snapshot can race with a replacement.

Construct a request-log throttle at the context that owns its budget, using
that context's configured limit and period. Reuse it across requests and include
the last allowed event. Do not retain cluster-specific sender/configuration in
process-global mutable defaults. Gate expensive debug formatting on the logger's
enabled level.

Hold topology locks only while selecting a consistent routing snapshot. Release
them before waiting for activation or network responses. An address snapshot
does not establish a distributed activation lease; preserve existing topology,
response and retry contracts unless explicitly changing that protocol.

Protect these boundaries through observable cache operations, logging under
fake time, and actor/channel-controlled response completion. Avoid private call
counts, load-loop timing thresholds and unregistered-kind scenarios that accept
nil without proving routing. See the fk54 audit and its named regression cases
in `docs/compliance/cluster-runtime-performance-audit.md`.
