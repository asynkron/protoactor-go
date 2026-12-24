package benchmark

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// Observation is a sanitized publication input, not a native fact or receipt.
// Native ingestion, source checkpoints and graph validation remain required.
type Observation struct {
	SchemaVersion string                 `json:"schema_version"`
	State         string                 `json:"state"`
	IdentityKey   string                 `json:"identity_key"`
	InputSHA256   string                 `json:"manifest_sha256"`
	Kind          string                 `json:"kind"`
	Mode          string                 `json:"mode"`
	RunID         string                 `json:"run_id"`
	Revision      string                 `json:"git_sha"`
	ConfigID      string                 `json:"configuration_id"`
	Config        Config                 `json:"parameters"`
	Environment   ObservationEnvironment `json:"environment"`
	StartedAt     time.Time              `json:"started_at"`
	EndedAt       time.Time              `json:"ended_at"`
	Completed     Work                   `json:"completed"`
	ElapsedNS     int64                  `json:"elapsed_ns"`
	Unit          string                 `json:"unit"`
	Profile       *ProfileSummary        `json:"profile,omitempty"`
	Telemetry     *TelemetrySummary      `json:"telemetry,omitempty"`
}

// ObservationEnvironment excludes free-form CPU descriptions and machine data.
type ObservationEnvironment struct {
	GoVersion   string `json:"go_version"`
	OS          string `json:"os"`
	Arch        string `json:"architecture"`
	LogicalCPUs int    `json:"logical_cpus"`
	GOMAXPROCS  int    `json:"gomaxprocs"`
}

var publicGoVersion = regexp.MustCompile(`^go[0-9]+\.[0-9]+(\.[0-9]+)?((beta|rc)[0-9]+)?$`)

// DecodeObservationManifest accepts one bounded final manifest, never the
// pending telemetry POST. Parser diagnostics cannot disclose input contents.
func DecodeObservationManifest(input io.Reader) (Manifest, error) {
	data, err := io.ReadAll(io.LimitReader(input, (2<<20)+1))
	if err != nil || len(data) > 2<<20 {
		return Manifest{}, errors.New("manifest unavailable or exceeds 2 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var m Manifest
	if decoder.Decode(&m) != nil || decoder.Decode(new(any)) != io.EOF {
		return Manifest{}, errors.New("expected one final workload manifest with known fields")
	}
	return m, nil
}

// PrepareObservation validates completed work against an independently selected
// measured revision. It never writes a fact, receipt or source checkpoint.
func PrepareObservation(m Manifest, revision string) (Observation, error) {
	if err := validateObservationRun(m, revision); err != nil {
		return Observation{}, err
	}
	encoded, err := json.Marshal(m)
	if err != nil || len(encoded) > 2<<20 {
		return Observation{}, errors.New("manifest encoding failed or exceeds 2 MiB")
	}
	o := Observation{SchemaVersion: "protoactor.benchmark-observation.v1", State: "prepared", InputSHA256: observationDigest(encoded),
		Mode: m.Mode, RunID: m.RunID, Revision: revision, Config: m.Config, StartedAt: m.StartedAt, EndedAt: m.EndedAt,
		Completed: m.Completed, ElapsedNS: m.ElapsedNS, Unit: m.Unit,
		Environment: ObservationEnvironment{GoVersion: m.Environment.GoVersion, OS: m.Environment.OS, Arch: m.Environment.Arch,
			LogicalCPUs: m.Environment.LogicalCPUs, GOMAXPROCS: m.Environment.GOMAXPROCS}}
	switch m.Mode {
	case "profiling":
		if m.Profile == nil || m.Telemetry != nil {
			return Observation{}, errors.New("profiling requires exactly one profile summary")
		}
		p, err := validateObservationProfile(*m.Profile, m)
		if err != nil {
			return Observation{}, err
		}
		o.Kind, o.Profile = "pprof-"+p.Kind, &p
		config, _ := json.Marshal(struct {
			Config   Config          `json:"parameters"`
			Kind     string          `json:"profile_kind"`
			Sampling ProfileSampling `json:"sampling"`
		}{m.Config, p.Kind, p.Sampling})
		o.ConfigID = observationDigest(config)
	case "instrumented":
		if m.Telemetry == nil || m.Profile != nil {
			return Observation{}, errors.New("instrumented run requires exactly one telemetry summary")
		}
		s, err := validateObservationTelemetry(*m.Telemetry, m)
		if err != nil {
			return Observation{}, err
		}
		o.Kind, o.Telemetry, o.ConfigID = "benchmark-otel", &s, s.Identity.ConfigID
	default:
		return Observation{}, errors.New("publication input requires separate profiling or instrumented mode")
	}
	// One immutable staging identity per source kind and measured run. Changed
	// input for that identity conflicts instead of replacing accepted evidence.
	o.IdentityKey = observationDigest([]byte(o.Kind + "/" + revision + "/" + m.RunID))
	return o, nil
}

func validateObservationRun(m Manifest, revision string) error {
	if (!validHex(revision, 20) && !validHex(revision, 32)) || m.Environment.GitSHA != revision || !validHex(m.RunID, 16) ||
		m.SchemaVersion != "protoactor.workload-run.v1" || m.Status != "success" || m.Error != "" ||
		!utcTime(m.StartedAt) || !utcTime(m.EndedAt) || m.EndedAt.Before(m.StartedAt) ||
		!publicGoVersion.MatchString(m.Environment.GoVersion) || len(m.Environment.GoVersion) > 40 ||
		(m.Environment.OS != "windows" && m.Environment.OS != "linux" && m.Environment.OS != "darwin") ||
		(m.Environment.Arch != "amd64" && m.Environment.Arch != "arm64") ||
		m.Environment.LogicalCPUs < 1 || m.Environment.LogicalCPUs > 65536 || m.Environment.GOMAXPROCS != m.Config.GOMAXPROCS {
		return errors.New("manifest identity, environment, completion or UTC window is invalid")
	}
	want, err := m.Config.Expected()
	if err != nil || len(m.Warmup) != m.Config.Warmup || len(m.Samples) != m.Config.Repeats || m.ElapsedNS < 0 {
		return errors.New("manifest configuration or iteration coverage is incomplete")
	}
	unit := "actors"
	if m.Config.Workload == "ping" {
		unit = "round_trips"
	}
	var total Work
	var elapsed int64
	previous := m.StartedAt
	for i, sample := range append(append([]Sample{}, m.Warmup...), m.Samples...) {
		if sample.Index != i || sample.Status != "success" || sample.Completed != want || sample.ElapsedNS < 0 || sample.SetupNS < 0 || sample.TeardownNS < 0 ||
			!utcTime(sample.StartedAt) || !utcTime(sample.EndedAt) || sample.StartedAt.Before(previous) || sample.EndedAt.Before(sample.StartedAt) || sample.EndedAt.After(m.EndedAt) {
			return errors.New("manifest contains incomplete or invalid iterations")
		}
		previous = sample.EndedAt
		if i >= m.Config.Warmup {
			if elapsed > math.MaxInt64-sample.ElapsedNS {
				return errors.New("manifest elapsed total overflows")
			}
			elapsed += sample.ElapsedNS
			total.Add(want)
		}
	}
	if total != m.Completed || elapsed != m.ElapsedNS || m.Unit != unit {
		return errors.New("manifest measured totals or units disagree with completed work")
	}
	return nil
}

func utcTime(t time.Time) bool {
	_, offset := t.Zone()
	return !t.IsZero() && offset == 0
}

func validateObservationProfile(p ProfileSummary, m Manifest) (ProfileSummary, error) {
	if p.SchemaVersion != "protoactor.profile-summary.v1" || p.Status != "valid" || p.RunID != m.RunID || p.Revision != m.Environment.GitSHA ||
		!validHex(p.ArtifactSHA256, 32) || p.ArtifactBytes < 1 || p.ArtifactBytes > 64<<20 {
		return ProfileSummary{}, errors.New("profile validity or manifest linkage is missing")
	}
	want := []struct{ kind, unit string }{{"samples", "count"}, {"cpu", "nanoseconds"}}
	scope := "collector start through warm-up, iteration setup, work, joined teardown and inter-iteration runner overhead"
	if p.Kind == "cpu" {
		if p.Sampling != (ProfileSampling{CPUHz: 100, PeriodType: "cpu", PeriodUnit: "nanoseconds", Period: 10000000}) {
			return ProfileSummary{}, errors.New("invalid CPU sampling")
		}
	} else if p.Kind == "memory" {
		want = []struct{ kind, unit string }{{"alloc_objects", "count"}, {"alloc_space", "bytes"}, {"inuse_objects", "count"}, {"inuse_space", "bytes"}}
		scope = "process-lifetime cumulative allocations, including startup and warm-up; live heap after all iterations and joined cleanup, forced GC, before summary generation; not measured-phase deltas"
		if p.Sampling.MemoryRateBytes < 1 || p.Sampling.Period != int64(p.Sampling.MemoryRateBytes) || p.Sampling.PeriodType != "space" || p.Sampling.PeriodUnit != "bytes" ||
			p.Sampling.CPUHz != 0 || p.Sampling.BlockRateNS != 0 || p.Sampling.HeapPoint != "after all iterations and joined cleanup; forced GC; before summary generation" {
			return ProfileSummary{}, errors.New("invalid memory sampling or heap capture point")
		}
	} else {
		return ProfileSummary{}, errors.New("fact staging supports CPU and memory profiles only")
	}
	if p.Scope != scope || len(p.Metrics) != len(want) {
		return ProfileSummary{}, errors.New("profile scope or sample types are incomplete")
	}
	// Allocate a detached projection: later mutation of caller input cannot
	// modify a prepared observation, including its nested top-cost slices.
	p.Metrics = append([]ProfileMetric{}, p.Metrics...)
	for i, metric := range p.Metrics {
		minimum := 1
		if p.Kind == "memory" && i < 2 {
			minimum = 10
		}
		if metric.Type != want[i].kind || metric.Unit != want[i].unit || metric.Total <= 0 || metric.PositiveSamples < minimum ||
			int64(metric.PositiveSamples) > metric.Total || i == 0 && p.Kind == "cpu" && metric.Total < 20 || len(metric.Top) < 1 || len(metric.Top) > 10 {
			return ProfileSummary{}, errors.New("invalid or undersampled profile metric")
		}
		p.Metrics[i].Top = append([]ProfileCost{}, metric.Top...)
		seen := make(map[string]bool)
		var flat int64
		for _, cost := range p.Metrics[i].Top {
			if cost.Function != "[unknown]" && cost.Function != "[other]" && PublicFunctionName(cost.Function) != cost.Function ||
				seen[cost.Function] || cost.Flat < 0 || cost.Cumulative <= 0 || cost.Flat > cost.Cumulative || cost.Cumulative > metric.Total || flat > metric.Total-cost.Flat {
				return ProfileSummary{}, errors.New("invalid or unsafe profile top costs")
			}
			seen[cost.Function] = true
			flat += cost.Flat
		}
	}
	return p, nil
}

func validateObservationTelemetry(s TelemetrySummary, m Manifest) (TelemetrySummary, error) {
	identity := SignalIdentity{Service: "protoactor.benchmark." + m.Config.Workload, RunID: m.RunID, Workload: m.Config.Workload, Revision: m.Environment.GitSHA,
		ConfigID: telemetryConfigurationID(m.Config, s.Limit, true)}
	if s.SchemaVersion != "protoactor.benchmark-telemetry.v1" || s.WorkloadStatus != "success" || s.ExportStatus != "success" || s.ExportDrops != 0 ||
		s.Identity != identity || s.Policy != samplingPolicy || s.Limit < 1 || s.Limit > 256 || !s.StartedAt.Equal(m.StartedAt) || !s.EndedAt.Equal(m.EndedAt) ||
		!utcTime(s.StartedAt) || !utcTime(s.EndedAt) {
		return TelemetrySummary{}, errors.New("telemetry identity, window or final export is invalid")
	}
	selected, err := SelectSignals(identity, s.Signals)
	if err != nil {
		return TelemetrySummary{}, err
	}
	eligible := m.Completed.Messages + int64(m.Config.Parallelism*m.Config.Repeats)
	if m.Config.Workload == "spawn" {
		eligible = 2*m.Completed.Actors - int64(m.Config.Parallelism*m.Config.Repeats)
	}
	sampled := min(eligible, int64(s.Limit))
	if s.Eligible != eligible || s.Sampled != sampled || s.Sampled < 1 || s.Dropped != eligible-sampled || int64(len(selected.Logs)) != sampled ||
		len(selected.Spans) != len(selected.Logs)+m.Config.Repeats || s.ExportedSpans != len(selected.Spans) || s.ExportedLogs != len(selected.Logs) {
		return TelemetrySummary{}, errors.New("telemetry coverage, sampling or acknowledgement counts disagree")
	}
	roots := make(map[string]bool)
	for _, span := range selected.Spans {
		if !utcTime(span.StartedAt) || !utcTime(span.EndedAt) || span.StartedAt.Before(m.StartedAt) || span.EndedAt.After(m.EndedAt) {
			return TelemetrySummary{}, errors.New("selected span is outside the manifest UTC window")
		}
		if span.Operation == "iteration" {
			if roots[span.TraceID] {
				return TelemetrySummary{}, errors.New("multiple iteration roots in one trace")
			}
			roots[span.TraceID] = true
		}
	}
	if len(roots) != m.Config.Repeats {
		return TelemetrySummary{}, errors.New("measured iteration roots are incomplete")
	}
	for _, log := range selected.Logs {
		if !utcTime(log.Timestamp) {
			return TelemetrySummary{}, errors.New("selected log is not UTC")
		}
	}
	sort.Slice(selected.Spans, func(i, j int) bool {
		a, b := selected.Spans[i], selected.Spans[j]
		return a.TraceID+a.SpanID < b.TraceID+b.SpanID
	})
	sort.Slice(selected.Logs, func(i, j int) bool {
		a, b := selected.Logs[i], selected.Logs[j]
		return a.TraceID+a.SpanID < b.TraceID+b.SpanID
	})
	s.Signals = selected
	return s, nil
}

func observationDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// StageObservation atomically installs one immutable publication input in an
// existing private directory. Identical retries reuse it; conflicts fail closed.
// No native fact, receipt, checkpoint or live configuration is touched.
func StageObservation(directory string, m Manifest, revision string) (path string, reused bool, err error) {
	o, err := PrepareObservation(m, revision)
	if err != nil {
		return "", false, err
	}
	data, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return "", false, errors.New("observation encoding failed")
	}
	data = append(data, '\n')
	file, err := os.CreateTemp(directory, ".observation-*")
	if err != nil {
		return "", false, errors.New("staging directory unavailable")
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	err = errors.Join(writeErr, file.Sync(), file.Close())
	if err != nil {
		return "", false, errors.New("observation staging write failed")
	}
	path = filepath.Join(directory, o.IdentityKey+".json")
	if err := os.Link(file.Name(), path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return "", false, errors.New("atomic observation installation unavailable")
		}
		info, statErr := os.Lstat(path)
		if statErr != nil || !info.Mode().IsRegular() {
			return "", false, errors.New("existing observation is not a regular file")
		}
		existing, readErr := os.Open(path)
		if readErr != nil {
			return "", false, errors.New("existing observation unavailable")
		}
		prior, readErr := io.ReadAll(io.LimitReader(existing, int64(len(data))+1))
		closeErr := existing.Close()
		if readErr != nil || closeErr != nil || !bytes.Equal(prior, data) {
			return "", false, errors.New("immutable observation conflicts with this input")
		}
		return path, true, nil
	}
	return path, false, nil
}
