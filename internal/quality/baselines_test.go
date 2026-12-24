package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func TestBaselineCheckoutFreezesLinkedWorktreeAndCleansUp(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root := t.TempDir()
	git := func(directory string, args ...string) string {
		t.Helper()
		output, err := baselineGit(ctx, directory, args...)
		if err != nil {
			t.Fatal(err)
		}
		return output
	}
	git(root, "init", "-q")
	if err := os.WriteFile(filepath.Join(root, "workload.txt"), []byte("candidate workload"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(root, "add", "workload.txt")
	git(root, "-c", "user.name=Baseline Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "candidate")
	revision := git(root, "rev-parse", "HEAD")
	worktree := filepath.Join(t.TempDir(), "linked")
	git(root, "worktree", "add", "--detach", worktree, revision)
	checkout, measuredRevision, cleanup, err := baselineCheckout(worktree)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	info, err := os.Stat(filepath.Join(checkout, ".git"))
	if err != nil || !info.IsDir() {
		t.Fatalf("measurement checkout lacks a .git directory: %v", err)
	}
	if measuredRevision != revision || git(checkout, "rev-parse", "HEAD") != revision || git(checkout, "status", "--porcelain") != "" {
		t.Fatal("measurement checkout is not the exact clean candidate")
	}
	data, err := os.ReadFile(filepath.Join(checkout, "workload.txt"))
	if err != nil || string(data) != "candidate workload" {
		t.Fatalf("candidate content changed: %q, %v", data, err)
	}
	if err := cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Fatalf("measurement checkout remains after cleanup: %v", err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "workload.txt"), []byte("uncommitted"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, cleanup, err := baselineCheckout(worktree); err == nil {
		cleanup()
		t.Fatal("uncommitted workload was accepted as the candidate")
	}
}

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
	// The evidence adapter must retain completed work even when every
	// iteration fits in one clock tick, matching the runner's timing contract.
	zero := smokeFixture()
	zero.ElapsedNS = 0
	for _, samples := range [][]benchmark.Sample{zero.Warmup, zero.Samples} {
		for i := range samples {
			samples[i].ElapsedNS = 0
			samples[i].EndedAt = samples[i].StartedAt
		}
	}
	if err := validateSmoke("ping", zero); err != nil {
		t.Fatalf("zero-duration evidence rejected: %v", err)
	}
	for name, corrupt := range map[string]func(*benchmark.Manifest){
		"negative duration":  func(m *benchmark.Manifest) { m.Samples[0].ElapsedNS = -1 },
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
