# Canonical quality

`make quality` (or `go run ./internal/quality` on Windows) runs the same Revive
lint scope as `make lint`, followed by the root module's full tests with vet.
The test command uses `-count=1` and does not use short mode, so Consul provider
tests execute. Test JSON continues to feed Faktorial's quality evidence adapter;
lint, service startup and cleanup errors also fail the command.

The runner probes the integration services used by the root module:

| Service | Readiness requirement |
| --- | --- |
| Consul | An elected leader at `127.0.0.1:8500` |
| etcd | Healthy HTTP endpoint at `127.0.0.1:2379` |
| ZooKeeper | A client session is established at `127.0.0.1:8000` |

Use dedicated local test services with no production data. If a service is
missing, Docker with the Compose plugin must be available. The runner starts
only missing services from `internal/quality/compose.yml` in a unique project,
waits for readiness, and removes that project and its volumes after tests or
startup failure. Already-ready local services are left running. Fixed ports
match the existing provider integration tests and must be available when a
service needs starting. Readiness failures are errors, never test skips.
ZooKeeper readiness uses the existing Go client dependency; it does not require
optional four-letter admin commands such as `ruok` to be enabled.

The existing Kubernetes integration tests still report explicit skips outside
a Kubernetes environment. Examples are separate Go modules and are outside the
root module's `./...` traversal. The three benchmark modules also run short tests
with vet. Revive is pinned to `v1.15.0` and checks the full root-module scope,
matching `make lint`; it requires Go module download access on a cold cache.
