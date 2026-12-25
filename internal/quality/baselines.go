package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

type smokeEvidence struct {
	Command      []string             `json:"command"`
	ExpectedExit int                  `json:"expected_exit"`
	Manifest     benchmark.Manifest   `json:"manifest"`
	Exclusion    *exclusionEvidence   `json:"mixed_sink_exclusion,omitempty"`
	Observation  *observationEvidence `json:"publication_input,omitempty"`
}

type exclusionEvidence struct {
	InputSpans         int                        `json:"input_spans"`
	InputLogs          int                        `json:"input_logs"`
	ExcludedIdentities []benchmark.SignalIdentity `json:"excluded_identities"`
	Selected           benchmark.Signals          `json:"selected"`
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
	private, err := os.MkdirTemp("", "protoactor-smoke-binaries-*")
	if err != nil {
		return errors.New("smoke executable directory unavailable")
	}
	defer func() {
		if cleanupErr := os.RemoveAll(private); cleanupErr != nil {
			err = errors.Join(err, errors.New("private smoke executable cleanup failed"))
		}
	}()
	var evidence []smokeEvidence
	seen := make(map[string]bool)
	binaries := make(map[string]string)
	for _, workload := range []string{"ping", "spawn"} {
		module := "examples/actor-inprocess-benchmark"
		if workload == "spawn" {
			module = "examples/actor-spawn-benchmark"
		}
		// Reuse compiled code, not process state: every scenario still starts a
		// fresh CLI and attests the clean candidate before and after its work.
		binary := filepath.Join(private, workload)
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		fmt.Printf("Smoke executable: go -C %s build -mod=readonly -buildvcs=true -o <private-binary> .\n", module)
		if _, err := profileCommand(checkout, environment, "go", "-C", module, "build", "-mod=readonly", "-buildvcs=true", "-o", binary, "."); err != nil {
			return fmt.Errorf("%s smoke executable: %w", workload, err)
		}
		binaries[workload] = binary
		for repeat := 0; repeat < 5; repeat++ {
			args := []string{"-preset=smoke"}
			captured := make(chan benchmark.TelemetrySummary, 1)
			var sink *httptest.Server
			if repeat >= 2 {
				args = append(args, "-instrumented", "-telemetry-samples=32")
			}
			if repeat >= 3 {
				sink = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var summary benchmark.TelemetrySummary
					decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024*1024))
					decoder.DisallowUnknownFields()
					if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || decoder.Decode(&summary) != nil || decoder.Decode(new(any)) != io.EOF {
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					select {
					case captured <- summary:
						if repeat == 4 {
							w.WriteHeader(http.StatusServiceUnavailable)
						} else {
							w.WriteHeader(http.StatusNoContent)
						}
					default:
						w.WriteHeader(http.StatusConflict)
					}
				}))
				args = append(args, "-telemetry-endpoint="+sink.URL)
			}
			publicCommand := append([]string{workload + "-benchmark"}, args...)
			fmt.Printf("Actor workload smoke command: %s\n", strings.Join(publicCommand, " "))
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Dir = filepath.Join(checkout, module)
			cmd.Env = append(os.Environ(), environment...)
			cmd.Env = append(cmd.Env, "GOWORK=off", "GOFLAGS=")
			cmd.Stderr = os.Stderr
			output, err := cmd.Output()
			cancel()
			if sink != nil {
				sink.Close()
			}
			expectedExit := 0
			if repeat == 4 {
				expectedExit = 1
				exit, failed := err.(*exec.ExitError)
				if !failed || exit.ExitCode() != expectedExit {
					return fmt.Errorf("%s export failure smoke did not exit 1: %v", workload, err)
				}
			} else if err != nil {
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
			var exclusion *exclusionEvidence
			if repeat >= 2 {
				outcome := "disabled"
				if repeat == 3 {
					outcome = "success"
				} else if repeat == 4 {
					outcome = "failed"
				}
				exclusion, err = validateInstrumentedSmoke(workload, manifest, outcome, captured)
			} else {
				err = validateSmoke(workload, manifest)
			}
			if err != nil {
				return err
			}
			if seen[manifest.RunID] || manifest.Environment.GitSHA != revision {
				return errors.New("smoke manifests repeat a run ID or measure different revisions")
			}
			seen[manifest.RunID] = true
			item := smokeEvidence{Command: publicCommand, ExpectedExit: expectedExit, Manifest: manifest, Exclusion: exclusion}
			if repeat == 3 {
				// Use the real completed run plus the same mixed-service/run
				// input as the existing collector boundary proof.
				mixed := manifest
				summary := *manifest.Telemetry
				for _, identity := range exclusion.ExcludedIdentities {
					span, log := summary.Signals.Spans[0], summary.Signals.Logs[0]
					span.Identity, log.Identity = identity, identity
					summary.Signals.Spans = append(append([]benchmark.SpanRecord{}, summary.Signals.Spans...), span)
					summary.Signals.Logs = append(append([]benchmark.LogRecord{}, summary.Signals.Logs...), log)
				}
				mixed.Telemetry = &summary
				item.Observation, err = validateObservationStaging(mixed, revision)
				if err != nil {
					return err
				}
			}
			evidence = append(evidence, item)
			fmt.Printf("Actor workload smoke result: workload=%s mode=%s status=%s\n", workload, manifest.Mode, manifest.Status)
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
	data, encodeErr := json.Marshal(evidence)
	if encodeErr != nil {
		return errors.Join(encodeErr, file.Close())
	}
	data = append(data, '\n')
	_, err = file.Write(data)
	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	receipt := struct {
		File     string          `json:"file"`
		SHA256   string          `json:"sha256"`
		Bytes    int             `json:"bytes"`
		Evidence []smokeEvidence `json:"evidence"`
	}{filepath.Base(file.Name()), hex.EncodeToString(digest[:]), len(data), evidence}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	if err := writeCompressedEvidence(os.Stdout, "Baseline smoke", encoded); err != nil {
		return err
	}
	fmt.Println("Baseline smoke evidence saved: actor-baselines JSON (sanitized)")
	return runProfiles(checkout, revision, environment, binaries)
}

func validateInstrumentedSmoke(workload string, m benchmark.Manifest, outcome string, captured <-chan benchmark.TelemetrySummary) (*exclusionEvidence, error) {
	if m.Mode != "instrumented" || m.Telemetry == nil {
		return nil, errors.New("instrumented smoke omitted telemetry")
	}
	// Reuse the independent work/window validator, without relabelling the
	// retained manifest or comparing instrumented timings to baseline timings.
	work := m
	work.Mode, work.Telemetry = "baseline", nil
	if outcome == "failed" {
		if m.Status != "failed" || m.Error != "telemetry sink did not acknowledge export" {
			return nil, errors.New("failed sink did not fail the workload manifest")
		}
		work.Status, work.Error = "success", ""
	}
	if err := validateSmoke(workload, work); err != nil {
		return nil, err
	}
	s := m.Telemetry
	eligible := int64(8028) // (2 starts + 4012 messages) * 2 measured iterations.
	if workload == "spawn" {
		eligible = 4442 // (1111 requests + 1110 child results) * 2 iterations.
	}
	configID, configErr := hex.DecodeString(s.Identity.ConfigID)
	if s.SchemaVersion != "protoactor.benchmark-telemetry.v1" || s.WorkloadStatus != "success" || s.Identity.Service != "protoactor.benchmark."+workload || s.Identity.Workload != workload ||
		s.Identity.RunID != m.RunID || s.Identity.Revision != m.Environment.GitSHA || configErr != nil || len(configID) != 32 ||
		!s.StartedAt.Equal(m.StartedAt) || !s.EndedAt.Equal(m.EndedAt) || s.Policy != "first-N-measured-receives-per-run/v1" || s.Limit != 32 ||
		s.Eligible != eligible || s.Sampled != 32 || s.Dropped != eligible-32 || len(s.Signals.Spans) != 34 || len(s.Signals.Logs) != 32 {
		return nil, errors.New("instrumented smoke identity, window or budget mismatch")
	}
	if outcome == "disabled" {
		if s.ExportStatus != "disabled" || s.ExportedSpans != 0 || s.ExportedLogs != 0 || s.ExportDrops != 0 {
			return nil, errors.New("export-off smoke claimed export")
		}
	} else {
		if outcome == "success" && (s.ExportStatus != "success" || s.ExportedSpans != 34 || s.ExportedLogs != 32 || s.ExportDrops != 0) ||
			outcome == "failed" && (s.ExportStatus != "failed" || s.ExportedSpans != 0 || s.ExportedLogs != 0 || s.ExportDrops != 66) {
			return nil, errors.New("export-on smoke has incorrect acknowledgement/drop accounting")
		}
		select {
		case received := <-captured:
			expected := *s
			expected.ExportStatus, expected.ExportedSpans, expected.ExportedLogs, expected.ExportDrops = "pending", 0, 0, 0
			gotJSON, _ := json.Marshal(received)
			wantJSON, _ := json.Marshal(expected)
			if !bytes.Equal(gotJSON, wantJSON) {
				return nil, errors.New("local sink differs from manifest signals")
			}
		default:
			return nil, errors.New("export-on smoke has no local sink receipt")
		}
	}
	if _, err := benchmark.SelectSignals(s.Identity, s.Signals); err != nil {
		return nil, err
	}
	// Feed the real attribution boundary mixed local-sink records. Only service
	// or run identity differs, so the exclusion cannot rely on another filter.
	toolSpan, otherSpan := s.Signals.Spans[0], s.Signals.Spans[0]
	toolLog, otherLog := s.Signals.Logs[0], s.Signals.Logs[0]
	toolSpan.Identity.Service, toolLog.Identity.Service = "faktorial.worker", "faktorial.worker"
	otherRun := strings.Repeat("0", 32)
	if otherRun == s.Identity.RunID {
		otherRun = strings.Repeat("1", 32)
	}
	otherSpan.Identity.RunID, otherLog.Identity.RunID = otherRun, otherRun
	mixed := benchmark.Signals{Spans: append(append([]benchmark.SpanRecord{}, s.Signals.Spans...), toolSpan, otherSpan), Logs: append(append([]benchmark.LogRecord{}, s.Signals.Logs...), toolLog, otherLog)}
	selected, err := benchmark.SelectSignals(s.Identity, mixed)
	if err != nil || len(selected.Spans) != 34 || len(selected.Logs) != 32 {
		return nil, errors.New("mixed sink selection included foreign service or run")
	}
	return &exclusionEvidence{InputSpans: len(mixed.Spans), InputLogs: len(mixed.Logs), ExcludedIdentities: []benchmark.SignalIdentity{toolSpan.Identity, otherSpan.Identity}, Selected: selected}, nil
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
		m.Status != "success" || m.Error != "" || m.Telemetry != nil || m.Config != want || m.Completed != total || m.Unit != unit ||
		len(m.Warmup) != 1 || len(m.Samples) != 2 || m.ElapsedNS < 0 || m.StartedAt.IsZero() || m.EndedAt.Before(m.StartedAt) ||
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
		if sample.Index != i || sample.Status != "success" || sample.Completed != perIteration || sample.ElapsedNS < 0 ||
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
