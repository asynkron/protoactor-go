# Default Prometheus HTTP handler isolation

Feature **F17** lets an actor application developer expose Prometheus scrapes
without changing application responses registered on `http.DefaultServeMux` or
serving those application routes on the metrics listener. This is background
library and HTTP behavior, with no standalone UI. See the
[current story F17-US1](user-stories/F17-US1.md) and [inventory](README.md).
Reviewed against source on 2026-12-30, including merged change `b95f2326` (#1609).

## Configuration and incoming surfaces

Call `actor.WithDefaultPrometheusProvider()` to select port 2222, or supply
ports to select the first value only. Creating the option immediately constructs
the provider and starts `ListenAndServe` in a goroutine; startup does not wait
for `Configure` to apply the returned option. Applying that option assigns
`Config.MetricsProvider`. Set `Config.MetricsEnabled` explicitly to enable actor
metric emission; it defaults to false and is independent of starting the server.

The existing `actor-runtime` slice owns these ports in the
[backend manifest](backend-entry-points.json):

- `actor-runtime:go:WithDefaultPrometheusProvider:WithDefaultPrometheusProvider`
  configures the provider and initiates listener startup.
- `actor-runtime:http:GET:/` describes the conventional scrape request at `/`
  on the separate metrics listener, bound at `:<selected port>`. Its explicit
  `promhttp.Handler()` is attached directly to the server, without a path mux:
  other paths, including `/application-only`, also reach the scrape handler.
  `/` is not an exclusive route or an application-server registration.

The handler leaves `http.DefaultServeMux` untouched and does not dispatch its
application routes. This is HTTP handler isolation: the OpenTelemetry meter
provider is installed globally, and Prometheus default registration/gathering
remain process-wide. It is not a private telemetry registry per actor system.

## Failure and lifecycle limits

Exporter initialization failure returns a nil provider and no server. Listener
errors, including a port already in use, are ignored by the asynchronous startup;
the option supplies no readiness result. No server shutdown handle is exposed.
The server construction sets no authentication or TLS. Choose a suitable port
and deployment access controls, and check scrape availability operationally;
this API provides no automatic listener recovery or lifecycle control.

## Source and independently reviewed evidence

| Source | Responsibility |
| --- | --- |
| [config_opts.go](../../actor/config_opts.go) | Default/first port selection and eager provider construction before returning a ConfigOption. |
| [config.go](../../actor/config.go) | Disabled metrics default, provider construction, global installation, explicit HTTP handler and asynchronous listener startup. |
| [metrics.go](../../actor/metrics.go) | NewMetrics requires a nonnil provider and MetricsEnabled before enabling actor instrumentation. |

Framework `go` declaration `TestDefaultPrometheusHTTPIsolation` in
[config_test.go](../../actor/config_test.go) directly observes unchanged
application responses at `/` and `/application-only`, while the production
server's handler returns Prometheus counter output on both paths without
application content. It also checks the explicit `:12345` server address and
global meter-provider installation. It uses `httptest` requests against the
constructed production handler and restores HTTP/telemetry globals during cleanup.
Its independent expectations protect the owning boundary without sockets or
sleeps; no duplicate test is needed.

This is inspected test source, not an execution receipt. Default/first-port
selection and option timing are source-reviewed; live binding/readiness, actor
metric emission, startup failures and shutdown behavior have no mapped behavioral
execution evidence here. Native manifest validation checks structural metadata,
paths, joins and ownership; candidate validation and ordinary native quality
provide separate acceptance evidence.
