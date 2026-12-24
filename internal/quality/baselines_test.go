package main

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func smokeFixture() benchmark.Manifest {
	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	m := benchmark.Manifest{
		SchemaVersion: "protoactor.workload-run.v1", RunID: "0123456789abcdef0123456789abcdef", Mode: "baseline", Status: "success", Unit: "round_trips",
		Config:      benchmark.Config{Workload: "ping", Preset: "smoke", Size: 1003, Parallelism: 2, Throughput: 300, Batch: 100, Mailbox: 110, GOMAXPROCS: 2, Warmup: 1, Repeats: 2, Timeout: 30 * time.Second},
		Environment: benchmark.Environment{GitSHA: "0123456789abcdef0123456789abcdef01234567", GoVersion: "go1.26.0", OS: "windows", Arch: "amd64", CPU: "fixture CPU", LogicalCPUs: 4, GOMAXPROCS: 2},
		StartedAt:   start, EndedAt: start.Add(time.Minute), ElapsedNS: 200,
		Completed: benchmark.Work{RoundTrips: 4012, Messages: 8024},
	}
	for i := 0; i < 3; i++ {
		interval := start.Add(time.Duration(i+1) * time.Second)
		sample := benchmark.Sample{Index: i, StartedAt: interval, EndedAt: interval.Add(100 * time.Nanosecond), ElapsedNS: 100, SetupNS: 1000, TeardownNS: 2000, Completed: benchmark.Work{RoundTrips: 2006, Messages: 4012}, Status: "success"}
		if i == 0 {
			m.Warmup = append(m.Warmup, sample)
		} else {
			m.Samples = append(m.Samples, sample)
		}
	}
	return m
}

func TestSmokeEvidenceRejectsMisleadingManifests(t *testing.T) {
	if err := validateSmoke("ping", smokeFixture()); err != nil {
		t.Fatal(err)
	}
	for name, corrupt := range map[string]func(*benchmark.Manifest){
		"wrong input":        func(m *benchmark.Manifest) { m.Config.Batch = 99 },
		"missing repeat":     func(m *benchmark.Manifest) { m.Samples = m.Samples[:1] },
		"failed cleanup":     func(m *benchmark.Manifest) { m.Status, m.Error = "failed", "cleanup failed" },
		"partial work":       func(m *benchmark.Manifest) { m.Samples[1].Completed.RoundTrips-- },
		"warmup in total":    func(m *benchmark.Manifest) { m.Completed.RoundTrips += 2006 },
		"setup in elapsed":   func(m *benchmark.Manifest) { m.ElapsedNS += 1000 },
		"no source identity": func(m *benchmark.Manifest) { m.Environment.GitSHA = "" },
		"not UTC":            func(m *benchmark.Manifest) { m.StartedAt = m.StartedAt.In(time.FixedZone("other", 3600)) },
	} {
		t.Run(name, func(t *testing.T) {
			manifest := smokeFixture()
			corrupt(&manifest)
			if err := validateSmoke("ping", manifest); err == nil {
				t.Fatal("misleading smoke evidence was accepted")
			}
		})
	}
}
