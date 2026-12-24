package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

type smokeEvidence struct {
	Command  []string           `json:"command"`
	Manifest benchmark.Manifest `json:"manifest"`
}

// runBaselines belongs to canonical quality, not to an agent-session proof.
// Each CLI attests a clean checkout before and after its workload. Only
// sanitized manifests (no paths, hostnames or environment dumps) are retained.
func runBaselines(environment []string) (err error) {
	// cmd/go's VCS discovery requires a .git directory and omits stamps in
	// linked worktrees (.git files), even with -buildvcs=true. Measure a normal
	// disposable clone of the exact clean candidate, never unstamped source.
	checkout, revision, cleanup, err := baselineCheckout(".")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, cleanup()) }()
	var evidence []smokeEvidence
	seen := make(map[string]bool)
	for _, workload := range []string{"ping", "spawn"} {
		module := "examples/actor-inprocess-benchmark"
		if workload == "spawn" {
			module = "examples/actor-spawn-benchmark"
		}
		for repeat := 0; repeat < 2; repeat++ {
			args := []string{"-C", module, "run", "-mod=readonly", "-buildvcs=true", ".", "-preset=smoke"}
			fmt.Printf("Baseline smoke command: go %s\n", strings.Join(args, " "))
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			cmd := exec.CommandContext(ctx, "go", args...)
			cmd.Dir = checkout
			cmd.Env = append(os.Environ(), environment...)
			cmd.Env = append(cmd.Env, "GOWORK=off", "GOFLAGS=")
			cmd.Stderr = os.Stderr
			output, err := cmd.Output()
			cancel()
			if err != nil {
				return fmt.Errorf("%s smoke %d: %w\n%s", workload, repeat+1, err, output)
			}
			decoder := json.NewDecoder(bytes.NewReader(output))
			decoder.DisallowUnknownFields()
			var manifest benchmark.Manifest
			if err := decoder.Decode(&manifest); err != nil {
				return fmt.Errorf("decode %s smoke: %w", workload, err)
			}
			if err := decoder.Decode(new(any)); err != io.EOF {
				return errors.New("smoke stdout contains more than one JSON manifest")
			}
			if err := validateSmoke(workload, manifest); err != nil {
				return err
			}
			if seen[manifest.RunID] || manifest.Environment.GitSHA != revision {
				return errors.New("smoke manifests repeat a run ID or measure different revisions")
			}
			seen[manifest.RunID] = true
			evidence = append(evidence, smokeEvidence{Command: append([]string{"go"}, args...), Manifest: manifest})
			fmt.Printf("Baseline smoke manifest: %s", output)
		}
	}
	directory := os.Getenv("FAKTORIAL_QUALITY_EVIDENCE_DIR")
	if directory == "" {
		var err error
		directory, err = os.MkdirTemp("", "protoactor-baseline-evidence-*")
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, "actor-baselines-*.json")
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(evidence)
	err = errors.Join(err, file.Close())
	if err == nil {
		fmt.Println("Baseline smoke evidence saved: actor-baselines JSON (sanitized)")
	}
	return errors.Join(err, runProfiles(checkout, revision, environment))
}

func baselineCheckout(directory string) (string, string, func() error, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	root, err := baselineGit(ctx, directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", nil, err
	}
	revision, err := baselineGit(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return "", "", nil, err
	}
	status, err := baselineGit(ctx, root, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return "", "", nil, err
	}
	if status != "" {
		return "", "", nil, errors.New("baseline smoke requires a clean candidate checkout")
	}
	temporary, err := os.MkdirTemp("", "protoactor-baseline-checkout-*")
	if err != nil {
		return "", "", nil, err
	}
	cleanup := func() error { return os.RemoveAll(temporary) }
	checkout := filepath.Join(temporary, "source")
	if _, err := baselineGit(ctx, root, "clone", "--no-hardlinks", "--no-checkout", "--", root, checkout); err != nil {
		return "", "", nil, errors.Join(err, cleanup())
	}
	if _, err := baselineGit(ctx, checkout, "checkout", "--detach", revision); err != nil {
		return "", "", nil, errors.Join(err, cleanup())
	}
	return checkout, revision, cleanup, nil
}

func baselineGit(ctx context.Context, directory string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", directory}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("baseline checkout: %w: %s", err, output)
	}
	return strings.TrimSpace(string(output)), nil
}

func validateSmoke(workload string, m benchmark.Manifest) error {
	// Expectations are literal product values, independently of the workload's
	// Config.Expected and Preset implementation. Timings are never compared.
	want := benchmark.Config{Workload: workload, Preset: "smoke", Size: 1000, Parallelism: 1, Throughput: 300, Divisor: 10, GOMAXPROCS: 2, Warmup: 1, Repeats: 2, Timeout: 30 * time.Second}
	perIteration := benchmark.Work{Leaves: 1000, Actors: 1111, Result: 499500}
	total := benchmark.Work{Leaves: 2000, Actors: 2222, Result: 999000}
	unit := "actors"
	if workload == "ping" {
		want.Size, want.Parallelism, want.Batch, want.Mailbox, want.Divisor = 1003, 2, 100, 110, 0
		perIteration = benchmark.Work{RoundTrips: 2006, Messages: 4012}
		total = benchmark.Work{RoundTrips: 4012, Messages: 8024}
		unit = "round_trips"
	}
	id, err := hex.DecodeString(m.RunID)
	sha, shaErr := hex.DecodeString(m.Environment.GitSHA)
	if err != nil || len(id) != 16 || m.RunID != strings.ToLower(m.RunID) || shaErr != nil || len(sha) != 20 && len(sha) != 32 || m.SchemaVersion != "protoactor.workload-run.v1" || m.Mode != "baseline" ||
		m.Status != "success" || m.Error != "" || m.Config != want || m.Completed != total || m.Unit != unit ||
		len(m.Warmup) != 1 || len(m.Samples) != 2 || m.ElapsedNS <= 0 || m.StartedAt.IsZero() || m.EndedAt.Before(m.StartedAt) ||
		m.Environment.GoVersion == "" || m.Environment.OS == "" || m.Environment.Arch == "" ||
		m.Environment.CPU == "" || m.Environment.LogicalCPUs < 1 || m.Environment.GOMAXPROCS != 2 {
		return fmt.Errorf("%s smoke returned an invalid manifest", workload)
	}
	if _, offset := m.StartedAt.Zone(); offset != 0 {
		return errors.New("smoke start is not UTC")
	}
	if _, offset := m.EndedAt.Zone(); offset != 0 {
		return errors.New("smoke end is not UTC")
	}
	var elapsed int64
	for i, sample := range append(append([]benchmark.Sample{}, m.Warmup...), m.Samples...) {
		if sample.Index != i || sample.Status != "success" || sample.Completed != perIteration || sample.ElapsedNS <= 0 ||
			sample.SetupNS < 0 || sample.TeardownNS < 0 || sample.StartedAt.Before(m.StartedAt) || sample.EndedAt.After(m.EndedAt) || sample.EndedAt.Before(sample.StartedAt) {
			return fmt.Errorf("%s smoke returned incomplete iteration %d", workload, i)
		}
		_, startOffset := sample.StartedAt.Zone()
		_, endOffset := sample.EndedAt.Zone()
		if startOffset != 0 || endOffset != 0 {
			return errors.New("smoke iteration is not UTC")
		}
		if i > 0 {
			elapsed += sample.ElapsedNS
		}
	}
	if elapsed != m.ElapsedNS {
		return errors.New("smoke elapsed total includes non-measured work")
	}
	return nil
}
