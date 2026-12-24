package benchmark

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const observationRevision = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// Small, literal completed workload; expected work is independent of Expected.
func observationManifest() Manifest {
	start := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	work := Work{RoundTrips: 2, Messages: 4}
	return Manifest{SchemaVersion: "protoactor.workload-run.v1", RunID: strings.Repeat("a", 32), Mode: "profiling", Status: "success", Unit: "round_trips",
		Config:      Config{Workload: "ping", Preset: "smoke", Size: 2, Parallelism: 1, Throughput: 300, Batch: 1, Mailbox: 2, GOMAXPROCS: 1, Repeats: 1, Timeout: time.Second},
		Environment: Environment{GitSHA: observationRevision, GoVersion: "go1.25.0", OS: "windows", Arch: "amd64", CPU: "private-machine-description", LogicalCPUs: 8, GOMAXPROCS: 1},
		StartedAt:   start, EndedAt: start.Add(time.Second), Completed: work, ElapsedNS: 100,
		Warmup: []Sample{}, Samples: []Sample{{Index: 0, StartedAt: start, EndedAt: start.Add(100), Completed: work, ElapsedNS: 100, Status: "success"}}}
}

func observationCPU(t *testing.T) Manifest {
	t.Helper()
	m := observationManifest()
	p := SummarizeProfile(writeKnownProfile(t, knownCPUProfile()), "cpu")
	p.RunID, p.Revision, p.Sampling.CPUHz = m.RunID, m.Environment.GitSHA, 100
	m.Profile = &p
	return m
}

func observationOTel() Manifest {
	m := observationManifest()
	m.Mode = "instrumented"
	id := SignalIdentity{Service: "protoactor.benchmark.ping", Workload: "ping", RunID: m.RunID, Revision: observationRevision,
		ConfigID: telemetryConfigurationID(m.Config, 1, true)}
	root := SpanRecord{Identity: id, TraceID: strings.Repeat("1", 32), SpanID: strings.Repeat("1", 16), ParentID: strings.Repeat("0", 16), Operation: "iteration", StartedAt: m.StartedAt, EndedAt: m.EndedAt}
	child := root
	child.SpanID, child.ParentID, child.Operation = strings.Repeat("2", 16), root.SpanID, "ping.message"
	log := LogRecord{Identity: id, TraceID: child.TraceID, SpanID: child.SpanID, Operation: child.Operation, Event: "actor.receive.completed", Timestamp: m.StartedAt}
	m.Telemetry = &TelemetrySummary{SchemaVersion: "protoactor.benchmark-telemetry.v1", WorkloadStatus: "success", Identity: id, StartedAt: m.StartedAt, EndedAt: m.EndedAt,
		Policy: "first-N-measured-receives-per-run/v1", Limit: 1, Eligible: 5, Sampled: 1, Dropped: 4, ExportStatus: "success", ExportedSpans: 2, ExportedLogs: 1,
		Signals: Signals{Spans: []SpanRecord{root, child}, Logs: []LogRecord{log}}}
	return m
}

func TestObservationStagesOnceAndPreservesImmutableInput(t *testing.T) {
	m, dir := observationCPU(t), t.TempDir()
	path, reused, err := StageObservation(dir, m, observationRevision)
	if err != nil || reused {
		t.Fatalf("first stage: %t %v", reused, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var o Observation
	if err := json.Unmarshal(before, &o); err != nil {
		t.Fatal(err)
	}
	if o.State != "prepared" || o.Kind != "pprof-cpu" || o.Profile.Metrics[0].Total != 20 || o.Profile.Metrics[1].Total != 200000000 ||
		o.Profile.ArtifactSHA256 != m.Profile.ArtifactSHA256 || o.RunID != m.RunID || o.Revision != observationRevision || o.Config != m.Config {
		t.Fatalf("lost publication data: %+v", o)
	}
	if bytes.Contains(before, []byte("private")) || bytes.Contains(before, []byte("source.go")) {
		t.Fatal("private metadata escaped")
	}
	if retryPath, reused, err := StageObservation(dir, m, observationRevision); err != nil || !reused || retryPath != path {
		t.Fatalf("retry: %t %v", reused, err)
	}
	m.Profile.ArtifactSHA256 = strings.Repeat("c", 64)
	if _, _, err := StageObservation(dir, m, observationRevision); err == nil {
		t.Fatal("changed input overwrote immutable run")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("conflict changed staged bytes")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("retry or conflict left duplicate artifacts: %v", err)
	}
}

func TestObservationMixedSignalsExcludeEveryForeignIdentity(t *testing.T) {
	m := observationOTel()
	s := m.Telemetry
	for _, mutate := range []func(*SignalIdentity){
		func(id *SignalIdentity) { id.Service = "faktorial.worker" },
		func(id *SignalIdentity) { id.RunID = strings.Repeat("c", 32) },
		func(id *SignalIdentity) { id.Revision = strings.Repeat("c", 40) },
		func(id *SignalIdentity) { id.ConfigID = strings.Repeat("c", 64) },
		func(id *SignalIdentity) { id.Workload = "spawn" },
	} {
		span, log := s.Signals.Spans[1], s.Signals.Logs[0]
		mutate(&span.Identity)
		mutate(&log.Identity)
		s.Signals.Spans = append(s.Signals.Spans, span)
		s.Signals.Logs = append(s.Signals.Logs, log)
	}
	o, err := PrepareObservation(m, observationRevision)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Telemetry.Signals.Spans) != 2 || len(o.Telemetry.Signals.Logs) != 1 || o.Telemetry.Eligible != 5 || o.Telemetry.Dropped != 4 {
		t.Fatalf("foreign data included or coverage lost: %+v", o.Telemetry)
	}
	encoded, _ := json.Marshal(o)
	if bytes.Contains(encoded, []byte("faktorial.worker")) {
		t.Fatal("tooling included")
	}
}

func TestObservationRejectsIncompleteEvidenceWithoutWriting(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"failed workload", func(m *Manifest) { m.Status = "failed" }},
		{"missing iteration", func(m *Manifest) { m.Samples = nil }},
		{"incomplete work", func(m *Manifest) { m.Samples[0].Completed.Messages-- }},
		{"wrong revision", func(m *Manifest) { m.Environment.GitSHA = strings.Repeat("c", 40) }},
		{"wrong config", func(m *Manifest) { m.Config.Batch++ }},
		{"pending export", func(m *Manifest) { m.Telemetry.ExportStatus = "pending" }},
		{"local only", func(m *Manifest) { m.Telemetry.ExportStatus = "disabled" }},
		{"failed export", func(m *Manifest) { m.Telemetry.ExportDrops = 1 }},
		{"partial work export", func(m *Manifest) { m.Telemetry.WorkloadStatus = "failed" }},
		{"wrong summary config", func(m *Manifest) { m.Telemetry.Identity.ConfigID = strings.Repeat("c", 64) }},
		{"wrong window", func(m *Manifest) { m.Telemetry.EndedAt = m.EndedAt.Add(time.Second) }},
		{"out of window span", func(m *Manifest) { m.Telemetry.Signals.Spans[0].StartedAt = m.StartedAt.Add(-time.Second) }},
		{"missing signals", func(m *Manifest) { m.Telemetry.Signals = Signals{} }},
		{"sampling miscount", func(m *Manifest) { m.Telemetry.Dropped-- }},
		{"coverage miscount", func(m *Manifest) { m.Telemetry.Eligible++ }},
		{"missing acknowledgement", func(m *Manifest) { m.Telemetry.ExportedSpans-- }},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, dir := observationOTel(), t.TempDir()
			test.mutate(&m)
			if _, _, err := StageObservation(dir, m, observationRevision); err == nil {
				t.Fatal("invalid evidence staged")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatal("rejection changed staging state")
			}
		})
	}
	for _, mutate := range []func(*ProfileSummary){
		func(p *ProfileSummary) { p.Status = "undersampled" },
		func(p *ProfileSummary) { p.RunID = strings.Repeat("c", 32) },
		func(p *ProfileSummary) { p.Metrics = nil },
		func(p *ProfileSummary) { p.Metrics[1].Unit = "bytes" },
		func(p *ProfileSummary) { p.Metrics[0].Top[0].Function = "C:/private/person/file" },
		func(p *ProfileSummary) { p.Metrics[0].Top[0].Cumulative = 21 },
		func(p *ProfileSummary) { p.ArtifactSHA256 = "" },
		func(p *ProfileSummary) { p.Scope = "measured phase only" },
	} {
		m := observationCPU(t)
		mutate(m.Profile)
		if _, err := PrepareObservation(m, observationRevision); err == nil {
			t.Fatal("invalid profile accepted")
		}
	}
}

func TestObservationMemoryPreservesSampleTypesAndOwnsItsProjection(t *testing.T) {
	m := observationManifest()
	p := SummarizeProfile(writeKnownProfile(t, knownMemoryProfile()), "memory")
	p.RunID, p.Revision = m.RunID, observationRevision
	p.Sampling.MemoryRateBytes = 524288
	p.Sampling.HeapPoint = "after all iterations and joined cleanup; forced GC; before summary generation"
	m.Profile = &p
	o, err := PrepareObservation(m, observationRevision)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind, unit string
		total      int64
	}{{"alloc_objects", "count", 30}, {"alloc_space", "bytes", 6000}, {"inuse_objects", "count", 10}, {"inuse_space", "bytes", 2000}}
	for i, metric := range o.Profile.Metrics {
		if metric.Type != want[i].kind || metric.Unit != want[i].unit || metric.Total != want[i].total {
			t.Fatal("allocation and live heap conflated")
		}
	}
	p.Metrics[0].Top[0].Flat = 0
	if o.Profile.Metrics[0].Top[0].Flat != 30 {
		t.Fatal("caller mutation changed prepared observation")
	}
}

func TestObservationDecoderAndFailedInstallation(t *testing.T) {
	for _, input := range []string{`{}`, `{"secret":"private"}`, `{} {}`, strings.Repeat(" ", (2<<20)+1)} {
		m, err := DecodeObservationManifest(strings.NewReader(input))
		if err == nil {
			_, err = PrepareObservation(m, observationRevision)
		}
		if err == nil {
			t.Fatal("invalid manifest accepted")
		}
		if strings.Contains(err.Error(), "private") {
			t.Fatal("input content leaked through diagnostics")
		}
	}
	m := observationOTel()
	if _, _, err := StageObservation(filepath.Join(t.TempDir(), "missing"), m, observationRevision); err == nil {
		t.Fatal("unavailable directory accepted")
	}
}
