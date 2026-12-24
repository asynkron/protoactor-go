package benchmark

import (
	"context"
	"flag"
	"io"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestReceiveCompletionSharesSpanAndLogBoundary(t *testing.T) {
	identity := SignalIdentity{Service: "protoactor.benchmark.ping", Workload: "ping", RunID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Revision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ConfigID: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}
	run := &telemetryRun{identity: identity, options: TelemetryOptions{SampleLimit: 1}}
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(run))
	t.Cleanup(func() {
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	tracer := provider.Tracer("completion-boundary")
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	ctx, root := tracer.Start(context.Background(), "iteration", trace.WithTimestamp(start), trace.WithAttributes(attribute.String("benchmark.operation", "iteration")))
	_, receive := tracer.Start(ctx, "receive", trace.WithTimestamp(start), trace.WithAttributes(attribute.String("benchmark.operation", "ping.message")))
	// Fixed historical timestamps make a second, current wall-clock sample or
	// an SDK default End observably wrong, without a sleep or speed assertion.
	completed := start.Add(time.Nanosecond)
	run.completeReceive(receive, "ping.message", completed)
	receive.End() // Ordinary middleware cleanup must retain the completion boundary.
	root.End(trace.WithTimestamp(completed))
	selected, err := SelectSignals(identity, run.signals)
	if err != nil || len(selected.Spans) != 2 || len(selected.Logs) != 1 {
		t.Fatalf("completion lost correlation: %+v, %v", selected, err)
	}
	log := selected.Logs[0]
	if !log.Timestamp.Equal(completed) || log.SpanID != receive.SpanContext().SpanID().String() {
		t.Fatalf("incorrect completion log: %+v", log)
	}
	for _, span := range selected.Spans {
		if span.SpanID == log.SpanID && !span.EndedAt.Equal(completed) {
			t.Fatalf("receive span has a different completion boundary: %+v", span)
		}
	}
}

func TestCollectorSelectsExactRunAndRejectsBrokenCorrelation(t *testing.T) {
	identity := SignalIdentity{Service: "protoactor.benchmark.ping", Workload: "ping", RunID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Revision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ConfigID: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}
	now := time.Now().UTC()
	root := SpanRecord{Identity: identity, TraceID: "11111111111111111111111111111111", SpanID: "1111111111111111", ParentID: "0000000000000000", Operation: "iteration", StartedAt: now, EndedAt: now.Add(time.Second)}
	child := root
	child.SpanID, child.ParentID, child.Operation = "2222222222222222", root.SpanID, "ping.message"
	log := LogRecord{Identity: identity, TraceID: child.TraceID, SpanID: child.SpanID, Operation: child.Operation, Event: "actor.receive.completed", Timestamp: now}
	toolSpan, otherSpan, toolLog, otherLog := child, child, log, log
	toolSpan.Identity.Service, toolLog.Identity.Service = "faktorial.worker", "faktorial.worker"
	otherSpan.Identity.RunID, otherLog.Identity.RunID = "other", "other"
	mixed := Signals{Spans: []SpanRecord{toolSpan, root, otherSpan, child}, Logs: []LogRecord{toolLog, log, otherLog}}
	selected, err := SelectSignals(identity, mixed)
	if err != nil || len(selected.Spans) != 2 || len(selected.Logs) != 1 || selected.Spans[1] != child || selected.Logs[0] != log {
		t.Fatalf("mixed sink attribution: %+v, %v", selected, err)
	}
	for _, mutate := range []func(*Signals){
		func(s *Signals) { s.Spans[1].ParentID = "3333333333333333" },
		func(s *Signals) { s.Spans[1].ParentID = child.SpanID },
		func(s *Signals) { s.Logs[0].SpanID = root.SpanID },
		func(s *Signals) { s.Logs = nil },
		func(s *Signals) { s.Logs = append(s.Logs, log) },
	} {
		broken := Signals{Spans: []SpanRecord{root, child}, Logs: []LogRecord{log}}
		mutate(&broken)
		if _, err := SelectSignals(identity, broken); err == nil {
			t.Fatal("broken correlation/parentage accepted")
		}
	}
}

func TestTelemetryConfigurationAndBaselineIsolation(t *testing.T) {
	for _, args := range [][]string{
		{"-preset=smoke", "-telemetry-samples=4"},
		{"-preset=smoke", "-telemetry-endpoint=http://localhost"},
		{"-preset=smoke", "-instrumented", "-telemetry-samples=0"},
		{"-preset=smoke", "-instrumented", "-telemetry-samples=257"},
		{"-preset=smoke", "-instrumented", "-telemetry-endpoint=http://user:secret@localhost"},
		{"-preset=smoke", "-instrumented", "-telemetry-endpoint=http://localhost?secret=1"},
		{"-instrumented"},
	} {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		o := Register(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		if !o.Enabled() {
			t.Fatal("telemetry flag did not opt in")
		}
		if _, err := o.Resolve("ping"); err == nil {
			t.Fatalf("unsafe options accepted: %v", args)
		}
	}
	provider, propagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	c, _ := Preset("ping", "smoke")
	c.Warmup, c.Repeats = 0, 1
	m, err := Run(context.Background(), c, Environment{}, func(context.Context, Config) (Sample, error) {
		if otel.GetTracerProvider() != provider || otel.GetTextMapPropagator() != propagator {
			t.Fatal("baseline installed telemetry")
		}
		return Sample{}, context.Canceled
	})
	if err == nil || m.Telemetry != nil || m.Mode != "baseline" {
		t.Fatalf("baseline telemetry isolation: %+v, %v", m, err)
	}
}
