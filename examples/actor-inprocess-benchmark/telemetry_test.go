package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/examples/benchmark"
	"go.opentelemetry.io/otel"
)

func TestInstrumentedPingExportAndFailure(t *testing.T) {
	c, _ := benchmark.Preset("ping", "smoke")
	c.Size, c.Parallelism, c.Batch, c.Mailbox, c.Warmup, c.Repeats = 3, 1, 2, 3, 1, 1
	environment := benchmark.Environment{GitSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	for _, status := range []int{http.StatusNoContent, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			captured := make(chan benchmark.TelemetrySummary, 1)
			sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var summary benchmark.TelemetrySummary
				if err := json.NewDecoder(r.Body).Decode(&summary); err != nil {
					t.Error(err)
				}
				captured <- summary
				w.WriteHeader(status)
			}))
			defer sink.Close()
			previous := otel.GetTracerProvider()
			m, err := benchmark.RunInstrumented(context.Background(), c, environment, runBaseline, benchmark.TelemetryOptions{SampleLimit: 4, Endpoint: sink.URL})
			if otel.GetTracerProvider() != previous {
				t.Fatal("run did not release its global provider")
			}
			if status == http.StatusNoContent {
				if err != nil || m.Status != "success" || m.Telemetry.ExportStatus != "success" || m.Telemetry.ExportedLogs != 4 {
					t.Fatalf("export failed: %+v, %v", m, err)
				}
			} else if err == nil || m.Status != "failed" || m.Telemetry.ExportStatus != "failed" || m.Telemetry.ExportedLogs != 0 || m.Telemetry.ExportDrops != 9 {
				t.Fatalf("failed export succeeded: %+v, %v", m, err)
			}
			var observed benchmark.TelemetrySummary
			select {
			case observed = <-captured:
			default:
				t.Fatal("sink did not receive joined telemetry")
			}
			if observed.ExportStatus != "pending" || observed.Eligible != 7 || observed.Sampled != 4 || observed.Dropped != 3 || observed.Identity.RunID != m.RunID || !observed.StartedAt.Equal(m.StartedAt) || !observed.EndedAt.Equal(m.EndedAt) {
				t.Fatalf("wrong identity, window or sampling: %+v", observed)
			}
			if _, err := benchmark.SelectSignals(observed.Identity, observed.Signals); err != nil {
				t.Fatalf("real ping parentage/log correlation: %v", err)
			}
			foundMessage := false
			for _, log := range observed.Signals.Logs {
				foundMessage = foundMessage || log.Operation == "ping.message"
			}
			if !foundMessage || len(observed.Signals.Spans) != 5 {
				t.Fatal("no bounded real ping message sample")
			}
		})
	}
}

func TestInstrumentedCancellationExportsAfterActorCleanup(t *testing.T) {
	c, _ := benchmark.Preset("ping", "smoke")
	c.Parallelism, c.Batch, c.Mailbox, c.Warmup, c.Repeats = 1, 1, 2, 0, 1
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan struct{})
	acknowledged := make(chan bool, 1)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case <-stopped:
			acknowledged <- true
		default:
			acknowledged <- false
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer sink.Close()
	iteration := func(ctx context.Context, c benchmark.Config) (benchmark.Sample, error) {
		return runPing(ctx, c, func(ctx actor.Context) {
			switch ctx.Message().(type) {
			case *Msg:
				cancel() // Withhold the reply; the run cannot complete.
			case *actor.Stopped:
				close(stopped)
			}
		})
	}
	bounded, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	m, err := benchmark.RunInstrumented(bounded, c, benchmark.Environment{GitSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}, iteration, benchmark.TelemetryOptions{SampleLimit: 8, Endpoint: sink.URL})
	if !errors.Is(err, context.Canceled) || m.Status != "failed" || m.Telemetry.ExportStatus != "success" {
		t.Fatalf("cancelled run/independent cleanup: %+v, %v", m, err)
	}
	select {
	case joined := <-acknowledged:
		if !joined {
			t.Fatal("export preceded actor cleanup")
		}
	default:
		t.Fatal("cancelled workload prevented export")
	}
}
