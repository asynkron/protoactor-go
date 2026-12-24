package benchmark

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Test the capture/runner boundary with independently known work, not actor
// timing or sample counts. Existing workload tests own actor completion/cleanup.
func TestProfileArtifactLinksFinalizedBytesToWorkload(t *testing.T) {
	for _, kind := range []string{"cpu", "memory", "block"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "capture.pprof")
			options := ProfileOptions{}
			switch kind {
			case "cpu":
				options.CPUPath = path
			case "memory":
				options.MemoryPath = path
			case "block":
				options.BlockPath = path
			}
			capture, err := prepareCapture(t.TempDir(), options)
			if err != nil {
				t.Fatal(err)
			}
			defer capture.output.Close()
			rate := runtime.MemProfileRate
			if err := capture.start(); err != nil {
				t.Fatal(err)
			}
			config, _ := Preset("ping", "smoke")
			config.Size, config.Parallelism, config.Warmup, config.Repeats = 3, 1, 1, 2
			environment := Environment{GitSHA: strings.Repeat("a", 40)}
			m, err := capture.run(context.Background(), config, environment, knownProfileIteration)
			if err != nil || m.Status != "success" || m.Mode != "profiling" || m.Profile.Status != "captured" {
				t.Fatalf("capture failed: %+v, %v", m, err)
			}
			if m.ElapsedNS != 14 || m.Completed != (Work{RoundTrips: 6, Messages: 12}) || len(m.Warmup) != 1 {
				t.Fatalf("profiling changed measured accounting: %+v", m)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(data)
			artifact := m.Profile
			if artifact.RunID != m.RunID || artifact.Revision != environment.GitSHA || artifact.Kind != kind ||
				artifact.ArtifactSHA256 != hex.EncodeToString(digest[:]) || artifact.ArtifactBytes != int64(len(data)) || len(data) == 0 {
				t.Fatalf("artifact identity differs from finalized bytes/run: %+v", artifact)
			}
			if kind == "memory" && (artifact.Sampling.MemoryRateBytes != rate || artifact.Sampling.HeapPoint == "") ||
				kind == "cpu" && artifact.Sampling.CPUHz != 100 || kind == "block" && artifact.Sampling.BlockRateNS != 1 || runtime.MemProfileRate != rate {
				t.Fatalf("incorrect sampling settings: %+v", artifact.Sampling)
			}
			encoded, err := json.Marshal(artifact)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(encoded, []byte(path)) || bytes.Contains(encoded, []byte("capture.pprof")) {
				t.Fatal("artifact metadata exposed a private path")
			}
		})
	}
}

func knownProfileIteration(context.Context, Config) (Sample, error) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return Sample{StartedAt: start, EndedAt: start.Add(7 * time.Nanosecond), ElapsedNS: 7,
		SetupNS: 100, TeardownNS: 200, Completed: Work{RoundTrips: 3, Messages: 6}}, nil
}

type failingProfileOutput struct {
	bytes.Buffer
	writeErr, closeErr error
	short              bool
}

func (w *failingProfileOutput) Write(data []byte) (int, error) {
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	if w.short {
		return w.Buffer.Write(data[:len(data)/2])
	}
	return w.Buffer.Write(data)
}

func (w *failingProfileOutput) Close() error { return w.closeErr }

func TestProfileFailuresCannotBecomeSuccessfulCaptures(t *testing.T) {
	privateErr := errors.New("private output path must not be published")
	for _, test := range []struct {
		name   string
		output *failingProfileOutput
	}{
		{"write", &failingProfileOutput{writeErr: privateErr}},
		{"short write", &failingProfileOutput{short: true}},
		{"close", &failingProfileOutput{closeErr: privateErr}},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := &profileCapture{output: test.output, kind: "memory",
				writer: &captureWriter{destination: test.output, digest: sha256.New()}}
			if err := capture.start(); err != nil {
				t.Fatal(err)
			}
			config, _ := Preset("ping", "smoke")
			config.Size, config.Parallelism, config.Warmup, config.Repeats = 3, 1, 0, 1
			m, err := capture.run(context.Background(), config, Environment{GitSHA: strings.Repeat("a", 40)}, knownProfileIteration)
			if err == nil || m.Status != "failed" || m.Profile.Status != "capture_failed" || m.Profile.ArtifactSHA256 != "" {
				t.Fatalf("failed finalization accepted: %+v, %v", m, err)
			}
			if strings.Contains(m.Error, privateErr.Error()) {
				t.Fatal("collector diagnostic leaked to manifest")
			}
		})
	}
}

func TestFailedWorkloadCannotBecomeSuccessfulCapture(t *testing.T) {
	capture, err := prepareCapture(t.TempDir(), ProfileOptions{MemoryPath: filepath.Join(t.TempDir(), "heap.pprof")})
	if err != nil {
		t.Fatal(err)
	}
	if err := capture.start(); err != nil {
		t.Fatal(err)
	}
	config, _ := Preset("ping", "smoke")
	config.Size, config.Parallelism, config.Warmup, config.Repeats = 3, 1, 0, 1
	m, err := capture.run(context.Background(), config, Environment{GitSHA: strings.Repeat("a", 40)}, func(ctx context.Context, c Config) (Sample, error) {
		sample, _ := knownProfileIteration(ctx, c)
		return sample, errors.New("joined cleanup failed")
	})
	if err == nil || m.Status != "failed" || m.Profile.Status != "workload_failed" {
		t.Fatalf("failed workload accepted: %+v, %v", m, err)
	}
}

func TestManifestOutputFailureIsReportedWithoutPrivateDiagnostics(t *testing.T) {
	for _, output := range []*failingProfileOutput{
		{writeErr: errors.New("private file write")}, {closeErr: errors.New("private file close")},
	} {
		m := Manifest{Status: "success", Profile: &ProfileArtifact{Status: "captured"}}
		var stdout bytes.Buffer
		if err := emitManifest(m, &stdout, output); err == nil {
			t.Fatal("manifest output failure accepted")
		}
		var emitted Manifest
		if err := json.Unmarshal(stdout.Bytes(), &emitted); err != nil {
			t.Fatal(err)
		}
		if emitted.Status != "failed" || emitted.Profile.Status != "output_failed" || strings.Contains(stdout.String(), "private") {
			t.Fatalf("output failure hidden or exposed private diagnostics: %s", stdout.String())
		}
	}
	if err := emitManifest(Manifest{Status: "success"}, &failingProfileOutput{writeErr: io.ErrClosedPipe}, nil); err == nil {
		t.Fatal("stdout failure accepted")
	}
}

func TestProfileOutputAndCollectorSelection(t *testing.T) {
	root := t.TempDir()
	for _, options := range []ProfileOptions{{CPUPath: "cpu", MemoryPath: "heap"}, {CPUPath: "cpu", BlockPath: "block"}, {MemoryPath: "heap", BlockPath: "block"}} {
		if _, err := prepareCapture(root, options); err == nil {
			t.Fatal("combined collectors accepted")
		}
	}
	if _, err := newPrivateOutput(root, filepath.Join(root, "profile")); err == nil {
		t.Fatal("artifact inside checkout accepted")
	}
	path := filepath.Join(t.TempDir(), "profile")
	file, err := newPrivateOutput(root, path)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if _, err := newPrivateOutput(root, path); err == nil {
		t.Fatal("existing profile overwritten")
	}
	if capture, err := prepareCapture(root, ProfileOptions{}); err != nil || capture != nil {
		t.Fatal("baseline installed a collector")
	}
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	options := Register(fs)
	if err := fs.Parse([]string{"-preset=smoke", "-instrumented"}); err != nil {
		t.Fatal(err)
	}
	if err := options.ExecuteProfile(context.Background(), "ping", nil, io.Discard, ProfileOptions{CPUPath: path}); err == nil {
		t.Fatal("profiling with telemetry accepted")
	}
}
