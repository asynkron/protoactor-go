package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/asynkron/protoactor-go/examples/benchmark"
	"github.com/google/pprof/profile"
)

type profileEvidence struct {
	Command     []string                 `json:"command"`
	Manifest    benchmark.Manifest       `json:"manifest"`
	Top         []string                 `json:"pprof_top,omitempty"`
	Observation *observationEvidence     `json:"publication_input,omitempty"`
	Reconciled  bool                     `json:"artifact_reconciled,omitempty"`
	Invalid     []invalidProfileEvidence `json:"invalid_captures,omitempty"`
	Findings    []string                 `json:"hotspot_findings,omitempty"`
}

// runProfiles is called only by canonical quality in its owned clean clone.
// Executables/raw profiles and captured diagnostics stay private and are joined
// with cleanup on every exit. Only sanitized manifests and pprof rows survive.
func runProfiles(checkout, revision string, environment []string, binaries map[string]string) (err error) {
	private, err := os.MkdirTemp("", "protoactor-profiles-*")
	if err != nil {
		return errors.New("profile artifact directory unavailable")
	}
	defer func() {
		if cleanupErr := os.RemoveAll(private); cleanupErr != nil {
			err = errors.Join(err, errors.New("private profile artifact cleanup failed"))
		}
	}()
	var evidence []profileEvidence
	seen := make(map[string]bool)
	for _, workload := range []string{"ping", "spawn"} {
		module := "examples/actor-inprocess-benchmark"
		if workload == "spawn" {
			module = "examples/actor-spawn-benchmark"
		}
		// Smoke preparation owns these exact-candidate executables until this
		// phase returns. Reuse code only; each capture still gets a fresh process.
		binary := binaries[workload]
		if binary == "" {
			return fmt.Errorf("%s prepared profile executable unavailable", workload)
		}
		var baseline benchmark.Manifest
		for _, kind := range []string{"baseline", "cpu", "memory", "block"} {
			// Acceptance needs adequate real samples, not repeated performance
			// measurements. Keep the full measure workload and a warm-up, with
			// identical inputs for baseline/CPU/memory; the unchanged sample floors
			// below still fail insufficient captures rather than accepting zero cost.
			args := []string{"-preset=measure", "-warmup=1", "-repeats=1"}
			if kind == "block" {
				args = []string{"-preset=smoke"}
			}
			publicCommand := append([]string{workload + "-benchmark"}, args...)
			artifact := filepath.Join(private, workload+"-"+kind+".pprof")
			flag := map[string]string{"cpu": "-cpuprofile=", "memory": "-memprofile=", "block": "-blockprof="}[kind]
			if flag != "" {
				args = append(args, flag+artifact)
				publicCommand = append(publicCommand, flag+"<private-profile>")
			}
			fmt.Printf("Profile acceptance command: %s\n", strings.Join(publicCommand, " "))
			output, err := profileCommand(filepath.Join(checkout, module), environment, binary, args...)
			if err != nil {
				// stdout/stderr can contain paths; do not copy them into facts.
				return fmt.Errorf("%s %s capture failed; status=%s (private diagnostics withheld): %w", workload, kind, profileFailureStatus(output), err)
			}
			var m benchmark.Manifest
			decoder := json.NewDecoder(bytes.NewReader(output))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&m) != nil || decoder.Decode(new(any)) != io.EOF {
				return errors.New("profile acceptance received an invalid manifest stream")
			}
			if err := validateProfileRun(m, workload, revision); err != nil {
				return err
			}
			if seen[m.RunID] || len(m.RunID) != 32 {
				return errors.New("profile acceptance run identity invalid or repeated")
			}
			seen[m.RunID] = true
			item := profileEvidence{Command: publicCommand, Manifest: m}
			if kind == "baseline" {
				if m.Mode != "baseline" || m.Profile != nil {
					return errors.New("matching baseline enabled a collector")
				}
				baseline = m
			} else {
				if kind != "block" && (m.Config != baseline.Config || m.Completed != baseline.Completed) {
					return errors.New("profile inputs/work differ from matching baseline")
				}
				if m.Mode != "profiling" || m.Profile == nil || m.Profile.Status != "valid" || m.Profile.Kind != kind || m.Profile.RunID != m.RunID || m.Profile.Revision != revision {
					return errors.New("profile identity, mode or capture validity mismatch")
				}
				if err := reconcileProfile(artifact, *m.Profile); err != nil {
					return err
				}
				item.Reconciled = true
				if kind == "cpu" || kind == "memory" {
					item.Invalid, err = validateInvalidProfiles(private, artifact, m)
					if err != nil {
						return err
					}
					item.Observation, err = validateObservationStaging(m, revision)
					if err != nil {
						return err
					}
				}
				for _, metric := range m.Profile.Metrics {
					top, err := profileTop(checkout, environment, artifact, metric)
					if err != nil {
						return err
					}
					item.Top = append(item.Top, top)
					fmt.Print(top)
					cost := metric.Top[0]
					finding := fmt.Sprintf("%s/%s/%s: %s ranks first by cumulative cost, flat=%d cumulative=%d total=%d %s; sampled costs, no speedup comparison", workload, kind, metric.Type, cost.Function, cost.Flat, cost.Cumulative, metric.Total, metric.Unit)
					item.Findings = append(item.Findings, finding)
					fmt.Printf("Profile hotspot (%s): %s\n", metric.Type, finding)
				}
			}
			encoded, err := json.Marshal(m)
			if err != nil {
				return err
			}
			fmt.Printf("Profile acceptance manifest: %s\n", encoded)
			evidence = append(evidence, item)
		}
	}
	directory := os.Getenv("FAKTORIAL_QUALITY_EVIDENCE_DIR")
	return writeProfileEvidence(directory, evidence, os.Stdout)
}

// Keep a self-contained sanitized copy in the retained command output as well
// as the evidence directory. A temporary fallback file alone is not discoverable
// by later task stages, and progress output does not include every receipt.
func writeProfileEvidence(directory string, evidence []profileEvidence, output io.Writer) error {
	var err error
	if directory == "" {
		directory, err = os.MkdirTemp("", "protoactor-profile-evidence-*")
		if err != nil {
			return errors.New("sanitized profile evidence directory unavailable")
		}
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return errors.New("sanitized profile evidence directory unavailable")
	}
	file, err := os.CreateTemp(directory, "actor-profiles-*.json")
	if err != nil {
		return errors.New("sanitized profile evidence file unavailable")
	}
	data, err := json.Marshal(evidence)
	if err != nil {
		file.Close()
		os.Remove(file.Name())
		return errors.New("sanitized profile evidence encoding failed")
	}
	data = append(data, '\n')
	_, err = file.Write(data)
	err = errors.Join(err, file.Close())
	if err != nil {
		os.Remove(file.Name())
		return errors.New("sanitized profile evidence write failed")
	}
	digest := sha256.Sum256(data)
	// Basename is generated here, never supplied by a workload or local path.
	receipt := struct {
		File     string            `json:"file"`
		SHA256   string            `json:"sha256"`
		Bytes    int               `json:"bytes"`
		Evidence []profileEvidence `json:"evidence"`
	}{filepath.Base(file.Name()), hex.EncodeToString(digest[:]), len(data), evidence}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return errors.New("sanitized profile evidence receipt encoding failed")
	}
	return writeCompressedEvidence(output, "Profile acceptance", encoded)
}

// writeCompressedEvidence retains complete receipts without flooding the native
// log sink with repeated telemetry identities and displacing test failures.
func writeCompressedEvidence(output io.Writer, label string, encoded []byte) error {
	// Compress the entire receipt without dropping fields. Bound total output
	// as well as each line: authenticated retained reads have a 64 KiB tail cap.
	var compressed bytes.Buffer
	zipper := gzip.NewWriter(&compressed)
	_, writeErr := zipper.Write(encoded)
	if err := errors.Join(writeErr, zipper.Close()); err != nil {
		return errors.New("sanitized profile evidence compression failed")
	}
	encoded = compressed.Bytes()
	const partBytes = 2048
	parts := (len(encoded) + partBytes - 1) / partBytes
	var transport bytes.Buffer
	for offset, part := 0, 1; offset < len(encoded); offset, part = offset+partBytes, part+1 {
		chunk := encoded[offset:min(offset+partBytes, len(encoded))]
		fmt.Fprintf(&transport, "%s evidence gzip part %d/%d: %s\n", label, part, parts, base64.StdEncoding.EncodeToString(chunk))
	}
	// Leave space for native per-line prefixes and the final quality result.
	// An oversized receipt is a retention failure, never a partial success.
	if transport.Len() > 24*1024 {
		return errors.New("sanitized profile evidence exceeds retained transport budget")
	}
	if written, err := output.Write(transport.Bytes()); err != nil || written != transport.Len() {
		return errors.New("sanitized profile evidence output failed")
	}
	return nil
}

func profileCommand(directory string, environment []string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = directory
	cmd.Env = append(append(append([]string{}, os.Environ()...), environment...), "GOWORK=off", "GOFLAGS=")
	output, err := cmd.Output() // stderr is private, including on failure.
	if err != nil {
		if ctx.Err() != nil {
			return output, errors.New("profile operation deadline exceeded")
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return output, fmt.Errorf("profile operation exited with code %d", exit.ExitCode())
		}
		return output, errors.New("profile operation could not start")
	}
	return output, nil
}

func profileFailureStatus(output []byte) string {
	var m benchmark.Manifest
	if json.Unmarshal(output, &m) == nil && m.Profile != nil {
		switch m.Profile.Status {
		case "missing", "unavailable", "corrupt", "empty", "undersampled", "capture_failed", "workload_failed", "output_failed", "invalid_manifest", "artifact_mismatch", "sampling_mismatch", "unsupported":
			return m.Profile.Status
		}
	}
	return "unavailable"
}

func validateProfileRun(m benchmark.Manifest, workload, revision string) error {
	if m.SchemaVersion != "protoactor.workload-run.v1" || m.Status != "success" || m.Error != "" || m.Environment.GitSHA != revision || m.Config.Workload != workload ||
		len(m.Warmup) != m.Config.Warmup || len(m.Samples) != m.Config.Repeats || m.ElapsedNS < 0 {
		return errors.New("profile workload or revision did not complete successfully")
	}
	want, err := m.Config.Expected()
	if err != nil {
		return err
	}
	var total benchmark.Work
	for _, sample := range append(append([]benchmark.Sample{}, m.Warmup...), m.Samples...) {
		if sample.Status != "success" || sample.Completed != want || sample.ElapsedNS < 0 {
			return errors.New("profile iteration did not complete configured work")
		}
	}
	for range m.Config.Repeats {
		total.Add(want)
	}
	if total != m.Completed {
		return errors.New("profile work total mismatch")
	}
	return nil
}

// Reconcile independently from the artifact's sample values, not by calling
// SummarizeProfile again or treating pprof's rounded display as exact totals.
func reconcileProfile(path string, summary benchmark.ProfileSummary) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New("profile reconciliation artifact unavailable")
	}
	digest := sha256.Sum256(data)
	if summary.ArtifactSHA256 != hex.EncodeToString(digest[:]) || summary.ArtifactBytes != int64(len(data)) {
		return errors.New("profile reconciliation digest/size mismatch")
	}
	p, err := profile.ParseData(data)
	if err != nil || p.CheckValid() != nil || summary.SchemaVersion != "protoactor.profile-summary.v1" || summary.Status != "valid" {
		return errors.New("profile reconciliation schema mismatch")
	}
	want := []profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}}
	periodType := profile.ValueType{Type: "cpu", Unit: "nanoseconds"}
	period := int64(10000000)
	sampling := benchmark.ProfileSampling{CPUHz: 100}
	switch summary.Kind {
	case "cpu":
	case "memory":
		want = []profile.ValueType{{Type: "alloc_objects", Unit: "count"}, {Type: "alloc_space", Unit: "bytes"}, {Type: "inuse_objects", Unit: "count"}, {Type: "inuse_space", Unit: "bytes"}}
		periodType = profile.ValueType{Type: "space", Unit: "bytes"}
		period = int64(summary.Sampling.MemoryRateBytes)
		sampling = benchmark.ProfileSampling{MemoryRateBytes: summary.Sampling.MemoryRateBytes, HeapPoint: "after all iterations and joined cleanup; forced GC; before artifact hashing and manifest encoding"}
	case "block":
		want = []profile.ValueType{{Type: "contentions", Unit: "count"}, {Type: "delay", Unit: "nanoseconds"}}
		periodType, period = profile.ValueType{Type: "contentions", Unit: "count"}, 1
		sampling = benchmark.ProfileSampling{BlockRateNS: 1}
	default:
		return errors.New("profile reconciliation unsupported kind")
	}
	sampling.PeriodType, sampling.PeriodUnit, sampling.Period = periodType.Type, periodType.Unit, period
	if period <= 0 || p.PeriodType == nil || *p.PeriodType != periodType || p.Period != period || summary.Sampling != sampling || len(p.SampleType) != len(want) || len(summary.Metrics) != len(want) {
		return errors.New("profile reconciliation sampling/sample-type mismatch")
	}
	if summary.Kind == "cpu" {
		for _, sample := range p.Sample {
			if sample.Value[0] < 0 || sample.Value[0] > math.MaxInt64/period || sample.Value[1] != sample.Value[0]*period {
				return errors.New("profile reconciliation inconsistent CPU time")
			}
		}
	}
	for index, metric := range summary.Metrics {
		if *p.SampleType[index] != want[index] || metric.Type != want[index].Type || metric.Unit != want[index].Unit {
			return errors.New("profile reconciliation sample-type mismatch")
		}
		var total int64
		positive := 0
		flat, cumulative := make(map[string]int64), make(map[string]int64)
		for _, sample := range p.Sample {
			value := sample.Value[index]
			if value < 0 || total > math.MaxInt64-value {
				return errors.New("profile reconciliation invalid sample cost")
			}
			total += value
			if value == 0 {
				continue
			}
			positive++
			leaf := ""
			functions := make(map[string]struct{})
			for _, location := range sample.Location {
				if len(location.Line) == 0 {
					functions["[unknown]"] = struct{}{}
					if leaf == "" {
						leaf = "[unknown]"
					}
				}
				for _, line := range location.Line {
					name := "[unknown]"
					if line.Function != nil {
						name = benchmark.PublicFunctionName(line.Function.Name)
					}
					if leaf == "" {
						leaf = name
					}
					functions[name] = struct{}{}
				}
			}
			if leaf == "" {
				leaf = "[unknown]"
				functions[leaf] = struct{}{}
			}
			flat[leaf] += value
			for name := range functions {
				cumulative[name] += value
			}
		}
		minimum := 1
		if strings.HasPrefix(metric.Type, "alloc_") {
			minimum = 10
		}
		if total <= 0 || positive < minimum || metric.Type == "samples" && total < 20 || metric.Total != total || metric.PositiveSamples != positive {
			return errors.New("profile reconciliation totals/sample-type mismatch")
		}
		var costs []benchmark.ProfileCost
		for name, cost := range cumulative {
			costs = append(costs, benchmark.ProfileCost{Function: name, Flat: flat[name], Cumulative: cost})
		}
		sort.Slice(costs, func(i, j int) bool {
			if costs[i].Cumulative != costs[j].Cumulative {
				return costs[i].Cumulative > costs[j].Cumulative
			}
			if costs[i].Flat != costs[j].Flat {
				return costs[i].Flat > costs[j].Flat
			}
			return costs[i].Function < costs[j].Function
		})
		if len(costs) > 10 {
			costs = costs[:10]
		}
		if !slices.Equal(metric.Top, costs) {
			return errors.New("profile reconciliation flat/cumulative ranking mismatch")
		}
	}
	return nil
}

func profileTop(checkout string, environment []string, artifact string, metric benchmark.ProfileMetric) (string, error) {
	args := []string{"tool", "pprof", "-top", "-nodecount=10", "-nodefraction=0", "-symbolize=none", "-sample_index=" + metric.Type, "-unit=" + metric.Unit, artifact}
	output, err := profileCommand(checkout, environment, "go", args...)
	if err != nil {
		return "", err
	}
	return sanitizeProfileTop(output, metric)
}

func sanitizeProfileTop(output []byte, metric benchmark.ProfileMetric) (string, error) {
	// Retain only numeric top-table columns and sanitized function names. pprof
	// headers, paths, binary names and diagnostics are deliberately not copied.
	var rows []string
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || !strings.HasSuffix(fields[1], "%") || !strings.HasSuffix(fields[2], "%") || !strings.HasSuffix(fields[4], "%") {
			continue
		}
		valid := true
		for _, column := range fields[:5] {
			for _, r := range column {
				if !strings.ContainsRune("0123456789.eE+-%kMGTBnsumcog", r) {
					valid = false
				}
			}
		}
		if _, err := strconv.ParseFloat(strings.TrimSuffix(fields[1], "%"), 64); err != nil || !valid {
			continue
		}
		name := strings.TrimSuffix(strings.Join(fields[5:], " "), " (inline)")
		rows = append(rows, strings.Join(fields[:5], " ")+" "+benchmark.PublicFunctionName(name))
	}
	if len(rows) == 0 {
		return "", errors.New("pprof top returned no usable numeric rows")
	}
	return fmt.Sprintf("go tool pprof -top -nodecount=10 -nodefraction=0 -symbolize=none -sample_index=%s -unit=%s <private-profile>\nType: %s; unit: %s; exact total: %d\nflat flat%% sum%% cumulative cumulative%% function\n%s\n", metric.Type, metric.Unit, metric.Type, metric.Unit, metric.Total, strings.Join(rows, "\n")), nil
}
