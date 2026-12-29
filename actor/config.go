package actor

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/lmittmann/tint"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Config holds configuration options for an ActorSystem.
type Config struct {
	DeadLetterThrottleInterval  time.Duration      // throttle deadletter logging after this interval
	DeadLetterThrottleCount     int32              // throttle deadletter logging after this count
	DeadLetterRequestLogging    bool               // do not log dead-letters with sender
	DeveloperSupervisionLogging bool               // console log and promote supervision logs to Warning level
	DiagnosticsSerializer       func(Actor) string // extract diagnostics from actor and return as string
	MetricsProvider             metric.MeterProvider
	// MetricsEnabled toggles emission of Proto.Actor metrics.
	MetricsEnabled bool
	LoggerFactory  func(system *ActorSystem) *slog.Logger
}

func defaultConfig() *Config {
	return &Config{
		MetricsProvider:             nil,
		MetricsEnabled:              false,
		DeadLetterThrottleInterval:  1 * time.Second,
		DeadLetterThrottleCount:     3,
		DeadLetterRequestLogging:    true,
		DeveloperSupervisionLogging: false,
		DiagnosticsSerializer: func(_ Actor) string {
			return ""
		},
		LoggerFactory: func(system *ActorSystem) *slog.Logger {
			w := os.Stderr

			// create a new logger
			return slog.New(tint.NewHandler(w, &tint.Options{
				Level:      slog.LevelInfo,
				TimeFormat: time.Kitchen,
			})).With("lib", "Proto.Actor").
				With("system", system.ID)
		},
	}
}

func defaultPrometheusProvider(port int) metric.MeterProvider {
	provider, server := newDefaultPrometheusProvider(port)
	if server != nil {
		go func() {
			_ = server.ListenAndServe()
		}()
	}
	return provider
}

// newDefaultPrometheusProvider constructs the provider and its HTTP server
// without starting a listener.
func newDefaultPrometheusProvider(port int) (metric.MeterProvider, *http.Server) {
	exporter, err := prometheus.New()
	if err != nil {
		// TODO: handle initialization error appropriately
		// plog.Error("failed to initialize prometheus exporter", slog.Any("error", err))
		return nil, nil
	}

	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter.Reader))
	otel.SetMeterProvider(provider)

	// An explicit handler keeps the metrics listener independent of application
	// routes registered on http.DefaultServeMux.
	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: promhttp.Handler(),
	}
	return provider, server
}

// NewConfig returns a configuration with default values.
func NewConfig() *Config {
	return defaultConfig()
}
