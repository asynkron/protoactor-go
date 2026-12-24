package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asynkron/protoactor-go/examples/benchmark"
	"github.com/google/pprof/profile"
)

func TestCommandAnalyzesExistingArtifactsWithoutRecapture(t *testing.T) {
	// This minimal input exercises command wiring. Detailed costs, sampling,
	// privacy and invalid linkage are owned by benchmark's summary tests.
	p := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		PeriodType: &profile.ValueType{Type: "cpu", Unit: "nanoseconds"}, Period: 10000000,
		Sample: []*profile.Sample{{Value: []int64{20, 200000000}}},
	}
	var artifact bytes.Buffer
	if err := p.Write(&artifact); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(artifact.Bytes())
	id, revision := strings.Repeat("a", 32), strings.Repeat("b", 40)
	manifest := benchmark.Manifest{
		SchemaVersion: "protoactor.workload-run.v1", RunID: id, Mode: "profiling", Status: "success",
		Environment: benchmark.Environment{GitSHA: revision, CPU: "private machine"},
		Config:      benchmark.Config{Workload: "ping", Preset: "smoke", Size: 1, Parallelism: 1, Throughput: 300, Batch: 100, Mailbox: 110, GOMAXPROCS: 2, Repeats: 1, Timeout: 1000000000},
		Completed:   benchmark.Work{RoundTrips: 1, Messages: 2},
		Samples:     []benchmark.Sample{{Status: "success", Completed: benchmark.Work{RoundTrips: 1, Messages: 2}}},
		Profile: &benchmark.ProfileArtifact{
			SchemaVersion: "protoactor.profile-artifact.v1", RunID: id, Revision: revision, Kind: "cpu", Status: "captured",
			ArtifactSHA256: hex.EncodeToString(digest[:]), ArtifactBytes: int64(artifact.Len()),
			Scope:    "collector start through warm-up, iteration setup, work, joined teardown and inter-iteration runner overhead; includes collector overhead",
			Sampling: benchmark.ProfileSampling{CPUHz: 100},
		},
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifestPath, artifactPath := filepath.Join(dir, "manifest.json"), filepath.Join(dir, "private.pprof")
	for path, data := range map[string][]byte{manifestPath: encoded, artifactPath: artifact.Bytes()} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	if exit := run([]string{"-manifest", manifestPath, "-profile", artifactPath}, &stdout, &stderr); exit != 0 {
		t.Fatalf("analysis failed: exit=%d stderr=%s stdout=%s", exit, &stderr, &stdout)
	}
	var summary benchmark.ProfileSummary
	if err := json.Unmarshal(stdout.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Status != "valid" || summary.RunID != id || summary.Revision != revision || stderr.Len() != 0 || strings.Contains(stdout.String(), "private") {
		t.Fatalf("command lost linkage or exposed input metadata: %s %s", &stdout, &stderr)
	}
	for path, want := range map[string][]byte{manifestPath: encoded, artifactPath: artifact.Bytes()} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("analysis changed an input")
		}
	}
}

func TestCommandRejectsBadManifestAndArgumentsWithoutPrivateDiagnostics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private-machine.json")
	for _, data := range []string{"not JSON /private/machine", "{} {}", strings.Repeat(" ", (1<<20)+1)} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if exit := run([]string{"-manifest", path, "-profile", "/private/machine"}, &stdout, &stderr); exit != 1 {
			t.Fatalf("invalid manifest exit=%d", exit)
		}
		var summary benchmark.ProfileSummary
		if err := json.Unmarshal(stdout.Bytes(), &summary); err != nil {
			t.Fatal(err)
		}
		if summary.Status != "invalid_manifest" || summary.Metrics != nil || stderr.Len() != 0 || strings.Contains(stdout.String(), "private") {
			t.Fatalf("bad manifest produced misleading or private output: %s %s", &stdout, &stderr)
		}
	}
	for _, args := range [][]string{nil, {"-unknown=/private/machine"}, {"-manifest", path}, {"-manifest", path, "-profile", path, "/private/machine"}} {
		var stdout, stderr bytes.Buffer
		if exit := run(args, &stdout, &stderr); exit != 2 || stdout.Len() != 0 || strings.Contains(stderr.String(), "private") {
			t.Fatalf("argument error exposed input: exit=%d %s %s", exit, &stdout, &stderr)
		}
	}
	var stderr bytes.Buffer
	if exit := run([]string{"-manifest", path, "-profile", path}, privateErrorWriter{}, &stderr); exit != 1 || stderr.String() != "summary output failed\n" {
		t.Fatalf("output failure exposed private error or succeeded: exit=%d %s", exit, &stderr)
	}
}

type privateErrorWriter struct{}

func (privateErrorWriter) Write([]byte) (int, error) {
	return 0, errors.New("/private/machine")
}
