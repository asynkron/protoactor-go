package actor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// TestDefaultPrometheusHTTPIsolation protects coexistence with application
// routes while exercising the same provider/server construction as configuration.
func TestDefaultPrometheusHTTPIsolation(t *testing.T) {
	previousMux := http.DefaultServeMux
	previousRegisterer, previousGatherer := prometheus.DefaultRegisterer, prometheus.DefaultGatherer
	previousProvider := otel.GetMeterProvider()
	t.Cleanup(func() {
		http.DefaultServeMux = previousMux
		prometheus.DefaultRegisterer, prometheus.DefaultGatherer = previousRegisterer, previousGatherer
		otel.SetMeterProvider(previousProvider)
	})

	http.DefaultServeMux = http.NewServeMux()
	for _, path := range []string{"/", "/application-only"} {
		http.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("application response"))
		})
	}
	registry := prometheus.NewRegistry()
	prometheus.DefaultRegisterer, prometheus.DefaultGatherer = registry, registry

	provider, server := newDefaultPrometheusProvider(12345)
	if provider == nil || server == nil {
		t.Fatal("default Prometheus initialization failed")
	}
	t.Cleanup(func() {
		if err := provider.(*sdkmetric.MeterProvider).Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown metrics provider: %v", err)
		}
	})
	if server.Addr != ":12345" {
		t.Fatalf("metrics address = %q, want :12345", server.Addr)
	}
	if otel.GetMeterProvider() != provider {
		t.Fatal("default Prometheus provider was not installed globally")
	}

	counter, err := provider.Meter("http-isolation-test").Int64Counter("http_isolation_requests")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(context.Background(), 7)

	for _, path := range []string{"/", "/application-only"} {
		application := httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(application, httptest.NewRequest(http.MethodGet, path, nil))
		if application.Code != http.StatusOK || application.Body.String() != "application response" {
			t.Fatalf("application route %s changed: status %d, body %q", path, application.Code, application.Body.String())
		}

		metrics := httptest.NewRecorder()
		server.Handler.ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, path, nil))
		if metrics.Code != http.StatusOK || !strings.Contains(metrics.Body.String(), "# TYPE http_isolation_requests_total counter\n") {
			t.Fatalf("metrics scrape %s: status %d, body %q", path, metrics.Code, metrics.Body.String())
		}
		if strings.Contains(metrics.Body.String(), "application response") {
			t.Fatalf("metrics listener dispatched application route %s", path)
		}
	}
}
