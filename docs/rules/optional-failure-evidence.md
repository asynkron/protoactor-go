# Preserve operational failures in optional evidence

When a repository runner publishes optional evidence, keep its operational
verdict independent of publication. A returned setup, incomplete-result or
cleanup error should best-effort retain its concrete reason through the existing
failure envelope, without a complete result payload. If publication also fails,
retain the original error and print the evidence-write failure separately.

Complete test failures can still carry useful complete statistics even when
they invalidate a coverage profile. Do not replace those statistics with a
generic failure envelope. Keep profiles private until tests pass and owned
service cleanup succeeds; borrowed services remain owned by their caller.

Protect these contracts with deterministic inputs and decoded temporary
evidence at the runner boundary. External termination may prevent final
reporting and must never be treated as a completed run.

See [the coverage runner](../../internal/quality/README.md#coverage) and
its regression cases in `internal/quality/coverage_test.go`.
