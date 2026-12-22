# Canonical quality

`make quality` (or `.\make.cmd quality` on Windows) runs revive lint and
uncached full root-module tests with vet. Packages run serially because the
integration suites use fixed ports. Test JSON is translated into the existing
Faktorial evidence format; lint, service startup, cleanup, and test errors all
fail the gate. Lint failure does not suppress test execution. Infrastructure or
lint errors also prevent publishing comparable test-only baseline evidence.

The verifier host needs Go and Docker with Compose v2 supporting `up --wait`.
The runner starts an isolated Compose project containing Consul 1.21.4, etcd,
and ZooKeeper, waits for their health checks, and removes its containers and
volumes after tests or a startup failure. Ports 8500, 2379, and 8000 on loopback
must be free. Existing developer services are never stopped to free ports.
Missing Docker, occupied ports, or unhealthy services fail quality rather than
silently switching to short tests. Kubernetes integration tests retain their
existing environment-based skips when no Kubernetes service is configured.

On Windows, Docker Desktop must be running with its Linux engine available to
the verifier's user account. If Compose reports that
`//./pipe/dockerDesktopLinuxEngine` does not exist, start the installed Docker
Desktop app (or use `docker desktop start`) and wait until `docker version`
reports a server version. Then request a new native quality run. This startup
failure occurs before tests execute; revive warnings earlier in the log do not
establish a lint command failure. Do not remove service checks or enable short
tests to bypass an unavailable daemon.

`make lint`, `.\make.cmd lint`, and canonical quality share the same revive
command, formatter, and existing `@latest` tool version policy. Nested modules
under examples are outside the root module's `./...` test scope.
