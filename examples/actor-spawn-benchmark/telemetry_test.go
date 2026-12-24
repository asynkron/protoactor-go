package main

import (
	"context"
	"testing"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func TestInstrumentedSpawnIncludesDescendantsAndBounds(t *testing.T) {
	c, _ := benchmark.Preset("spawn", "smoke")
	c.Size, c.Warmup, c.Repeats = 10, 1, 1
	m, err := benchmark.RunInstrumented(context.Background(), c, benchmark.Environment{GitSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}, runBaseline, benchmark.TelemetryOptions{SampleLimit: 8})
	if err != nil {
		t.Fatal(err)
	}
	summary := m.Telemetry
	if m.Mode != "instrumented" || m.Completed != (benchmark.Work{Leaves: 10, Actors: 11, Result: 45}) || summary == nil || summary.ExportStatus != "disabled" ||
		summary.Eligible != 21 || summary.Sampled != 8 || summary.Dropped != 13 || len(summary.Signals.Logs) != 8 || len(summary.Signals.Spans) != 9 {
		t.Fatalf("wrong tree work or sampling: %+v", m)
	}
	if _, err := benchmark.SelectSignals(summary.Identity, summary.Signals); err != nil {
		t.Fatal(err)
	}
	spans := make(map[string]benchmark.SpanRecord)
	for _, span := range summary.Signals.Spans {
		spans[span.SpanID] = span
	}
	foundDescendant := false
	for _, span := range summary.Signals.Spans {
		if parent, exists := spans[span.ParentID]; exists && span.Operation == "spawn.request" && parent.Operation == "spawn.request" {
			foundDescendant = true
		}
	}
	if !foundDescendant {
		t.Fatal("no real child request has an actor parent")
	}
	baseline, err := benchmark.Run(context.Background(), c, benchmark.Environment{}, runBaseline)
	if err != nil || baseline.Mode != "baseline" || baseline.Telemetry != nil || baseline.Completed != m.Completed {
		t.Fatalf("baseline changed: %+v, %v", baseline, err)
	}
}
