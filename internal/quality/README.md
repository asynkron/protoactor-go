# Canonical quality

`make quality` (or `.\make.cmd quality` on Windows) runs revive lint and
uncached full root-module tests with vet, followed by short tests with vet in
the actor-inprocess-benchmark, actor-spawn-benchmark and remote-benchmark example
modules. Root packages run serially because the
integration suites use fixed ports. Test JSON is translated into the existing
Faktorial evidence format; lint, service startup, cleanup, and test errors all
fail the gate. Lint failure does not suppress test execution. Infrastructure or
lint errors also prevent publishing comparable test-only baseline evidence.

The runner first probes dedicated local test services: Consul must have an
elected leader at `127.0.0.1:8500`, etcd must report healthy at
`127.0.0.1:2379`, and ZooKeeper must establish a client session at
`127.0.0.1:8000`. Ready local services are borrowed and left running. Use
dedicated test services with no production data.

When services are missing, the verifier host needs Docker with Compose v2
supporting `up --wait`. The runner starts only missing services in an isolated
Compose project containing Consul 1.21.4, etcd, and ZooKeeper, waits for their
health checks, and removes its containers and volumes after tests or a startup
failure. Docker assigns a free loopback host port to each started service, so
concurrent quality projects do not compete for the default service ports.
The runner discovers these mappings, probes readiness at the selected endpoints,
and passes
`CONSUL_HTTP_ADDR`, `PROTOACTOR_TEST_ETCD_ADDR` and `PROTOACTOR_TEST_ZK_ADDR`
only to its test subprocesses. Standalone provider tests retain their existing
default endpoints when these variables are absent. Borrowed services are never
stopped by cleanup. ZooKeeper readiness uses the existing Go client dependency
and does not require optional four-letter admin commands such as `ruok`.
Missing Docker when needed or unhealthy services fail quality rather than
silently switching to short tests. Kubernetes integration tests retain their
existing environment-based skips when no Kubernetes service is configured.

When services need starting, the runner probes the selected Docker engine before
creating any Compose resources and requires a Linux server. On Windows, if that probe fails and the
current context selects `//./pipe/dockerDesktopLinuxEngine`, it starts the
installed Docker Desktop with `docker desktop start --timeout 120`, then polls
for a Linux server for up to two minutes. Each probe has a 15-second deadline
bounded by the overall readiness deadline. Launch acknowledgement alone does
not establish engine readiness. A final failure retains the last probe's stdout,
stderr and timeout cause. This happens inside the native quality run; a daemon
observed in an earlier agent session does not establish verifier readiness. Explicit
`DOCKER_HOST` overrides and other Docker contexts require their configured
daemon to be available; the runner never changes contexts or engine mode.

If automatic startup fails, start Docker Desktop as the verifier's user and
wait until `docker version` reports a server version before requesting native
quality again. Daemon readiness failures occur before tests execute; revive
warnings earlier in the log do not establish a lint command failure. Missing
prerequisites remain failures rather than silently switching to short tests.

`make lint`, `.\make.cmd lint`, and canonical quality share the same revive
package scope, formatter, and existing `@latest` tool version policy. The scope
excludes examples, persistence, and scheduler packages, matching the base lint
target. Both `-lint-only` and the Windows entry point's `-lint` alias run lint
without tests or services. Nested modules
under examples are outside the root module's `./...` test scope; the three
benchmark modules are explicitly included by the runner with read-only module
resolution. Interactive benchmark programs are not run.
