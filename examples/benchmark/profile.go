package benchmark

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"

	"github.com/google/pprof/profile"
)

// ProfileOptions selects one private artifact. Combining collectors is rejected
// to allow comparison against a matching uninstrumented baseline.
type ProfileOptions struct {
	CPUPath    string
	MemoryPath string
	BlockPath  string
}

// ProfileSummary contains only public-safe evidence, never profile metadata,
// filenames, mappings, labels, addresses or raw parser/command diagnostics.
// Metrics are omitted when capture or workload validity is unknown.
type ProfileSummary struct {
	SchemaVersion  string          `json:"schema_version"`
	RunID          string          `json:"run_id"`
	Revision       string          `json:"git_sha"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	ArtifactSHA256 string          `json:"artifact_sha256,omitempty"`
	ArtifactBytes  int64           `json:"artifact_bytes,omitempty"`
	Scope          string          `json:"scope"`
	Sampling       ProfileSampling `json:"sampling"`
	Metrics        []ProfileMetric `json:"metrics,omitempty"`
}

// ProfileSampling records collector settings and the actual profile period.
type ProfileSampling struct {
	CPUHz           int    `json:"cpu_hz,omitempty"`
	MemoryRateBytes int    `json:"memory_rate_bytes,omitempty"`
	BlockRateNS     int    `json:"block_rate_ns,omitempty"`
	PeriodType      string `json:"period_type,omitempty"`
	PeriodUnit      string `json:"period_unit,omitempty"`
	Period          int64  `json:"period,omitempty"`
	HeapPoint       string `json:"heap_point,omitempty"`
}

// ProfileMetric keeps sample types separate. Values are pprof's scaled estimates
// for sampled heaps; PositiveSamples counts stack records, not allocated objects.
type ProfileMetric struct {
	Type            string        `json:"type"`
	Unit            string        `json:"unit"`
	Total           int64         `json:"total"`
	PositiveSamples int           `json:"positive_samples"`
	Top             []ProfileCost `json:"top"`
}

// ProfileCost aggregates flat leaf and cumulative stack cost by safe function
// name, counting a recursive function only once per sample's cumulative cost.
type ProfileCost struct {
	Function   string `json:"function"`
	Flat       int64  `json:"flat"`
	Cumulative int64  `json:"cumulative"`
}

type profileCapture struct {
	file     *os.File
	writer   *captureWriter
	kind     string
	sampling ProfileSampling
}

// CPU StopCPUProfile has no error return. Retain underlying write failures
// explicitly, reading them only after Stop has joined its writer goroutine.
type captureWriter struct {
	destination io.Writer
	err         error
}

func (w *captureWriter) Write(data []byte) (int, error) {
	n, err := w.destination.Write(data)
	if n != len(data) && err == nil {
		err = io.ErrShortWrite
	}
	w.err = errors.Join(w.err, err)
	return n, err
}

func prepareCapture(root string, options ProfileOptions) (*profileCapture, error) {
	var path, kind string
	for _, candidate := range []struct{ path, kind string }{{options.CPUPath, "cpu"}, {options.MemoryPath, "memory"}, {options.BlockPath, "block"}} {
		if candidate.path == "" {
			continue
		}
		if path != "" {
			return nil, errors.New("use a separate process for each profile mode")
		}
		path, kind = candidate.path, candidate.kind
	}
	if path == "" {
		return nil, nil
	}
	if kind == "memory" && runtime.MemProfileRate <= 0 {
		return nil, errors.New("memory profiling is disabled")
	}
	file, err := newPrivateOutput(root, path)
	if err != nil {
		return nil, err
	}
	return &profileCapture{file: file, kind: kind, writer: &captureWriter{destination: file}}, nil
}

func (c *profileCapture) start() error {
	switch c.kind {
	case "cpu":
		if err := pprof.StartCPUProfile(c.writer); err != nil {
			return errors.New("CPU collector unavailable")
		}
		c.sampling.CPUHz = 100 // runtime/pprof.StartCPUProfile's fixed rate.
	case "memory":
		// Do not change MemProfileRate mid-process: the heap scaler assumes a
		// constant rate, including allocations predating workload entry.
		c.sampling.MemoryRateBytes = runtime.MemProfileRate
		c.sampling.HeapPoint = "after all iterations and joined cleanup; forced GC; before summary generation"
	case "block":
		runtime.SetBlockProfileRate(1)
		c.sampling.BlockRateNS = 1
	}
	return nil
}

func (c *profileCapture) finish(runID, revision string) *ProfileSummary {
	var err error
	switch c.kind {
	case "cpu":
		pprof.StopCPUProfile() // Joins the writer before closing/reading.
	case "memory":
		runtime.GC()
		err = pprof.WriteHeapProfile(c.writer)
	case "block":
		runtime.SetBlockProfileRate(0)
		err = pprof.Lookup("block").WriteTo(c.writer, 0)
	}
	err = errors.Join(err, c.writer.err, c.file.Close())
	summary := SummarizeProfile(c.file.Name(), c.kind)
	if err != nil {
		summary.Status, summary.Metrics = "capture_failed", nil
	}
	if summary.Status == "valid" && (c.kind == "cpu" && summary.Sampling.Period != 10000000 ||
		c.kind == "memory" && summary.Sampling.Period != int64(c.sampling.MemoryRateBytes) ||
		c.kind == "block" && summary.Sampling.Period != 1) {
		summary.Status, summary.Metrics = "corrupt", nil
	}
	summary.RunID, summary.Revision = runID, revision
	summary.Sampling.CPUHz = c.sampling.CPUHz
	summary.Sampling.MemoryRateBytes = c.sampling.MemoryRateBytes
	summary.Sampling.BlockRateNS = c.sampling.BlockRateNS
	summary.Sampling.HeapPoint = c.sampling.HeapPoint
	return &summary
}

// SummarizeProfile reads a bounded finalized pprof artifact and returns explicit
// validity with independent sample types. No invalid result implies zero cost.
// The caller binds the returned summary to its attested manifest/run identity.
func SummarizeProfile(path, kind string) ProfileSummary {
	s := ProfileSummary{SchemaVersion: "protoactor.profile-summary.v1", Kind: kind, Status: "missing",
		Scope: "collector start through warm-up, iteration setup, work, joined teardown and inter-iteration runner overhead"}
	if kind == "memory" {
		s.Scope = "process-lifetime cumulative allocations, including startup and warm-up; live heap after all iterations and joined cleanup, forced GC, before summary generation; not measured-phase deltas"
	}
	file, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.Status = "unavailable"
		}
		return s
	}
	defer file.Close()
	const limit = 64 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(data) > limit {
		s.Status = "unavailable"
		return s
	}
	digest := sha256.Sum256(data)
	s.ArtifactSHA256, s.ArtifactBytes = hex.EncodeToString(digest[:]), int64(len(data))
	if len(data) == 0 {
		s.Status = "empty"
		return s
	}
	// Bound decoded protobuf too: a small compressed file can expand far
	// beyond the artifact byte limit. Accept only the native protobuf format.
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		reader, zipErr := gzip.NewReader(bytes.NewReader(data))
		if zipErr != nil {
			s.Status = "corrupt"
			return s
		}
		data, err = io.ReadAll(io.LimitReader(reader, limit+1))
		err = errors.Join(err, reader.Close())
		if err != nil {
			s.Status = "corrupt"
			return s
		}
		if len(data) > limit {
			s.Status = "unavailable"
			return s
		}
	}
	p, err := profile.ParseUncompressed(data)
	if err != nil || p.CheckValid() != nil {
		s.Status = "corrupt"
		return s
	}
	return summarizeParsed(s, p)
}

func summarizeParsed(s ProfileSummary, p *profile.Profile) ProfileSummary {
	want := []profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}}
	switch s.Kind {
	case "memory":
		want = []profile.ValueType{{Type: "alloc_objects", Unit: "count"}, {Type: "alloc_space", Unit: "bytes"}, {Type: "inuse_objects", Unit: "count"}, {Type: "inuse_space", Unit: "bytes"}}
	case "block":
		want = []profile.ValueType{{Type: "contentions", Unit: "count"}, {Type: "delay", Unit: "nanoseconds"}}
	case "cpu":
	default:
		s.Status = "unsupported"
		return s
	}
	if len(p.SampleType) != len(want) || p.PeriodType == nil || p.Period <= 0 {
		s.Status = "corrupt"
		return s
	}
	// Copy only known vocabulary; never arbitrary profile strings.
	s.Sampling.Period = p.Period
	if s.Kind == "cpu" && p.PeriodType.Type == "cpu" && p.PeriodType.Unit == "nanoseconds" ||
		s.Kind == "memory" && p.PeriodType.Type == "space" && p.PeriodType.Unit == "bytes" ||
		s.Kind == "block" && p.PeriodType.Type == "contentions" && p.PeriodType.Unit == "count" {
		s.Sampling.PeriodType, s.Sampling.PeriodUnit = p.PeriodType.Type, p.PeriodType.Unit
	} else {
		s.Status = "corrupt"
		return s
	}
	s.Status = "valid"
	for index, expected := range want {
		if p.SampleType[index].Type != expected.Type || p.SampleType[index].Unit != expected.Unit {
			s.Status, s.Metrics = "corrupt", nil
			return s
		}
		metric, ok := aggregateMetric(p, index, expected)
		if !ok {
			s.Status, s.Metrics = "corrupt", nil
			return s
		}
		s.Metrics = append(s.Metrics, metric)
		minimum := 1
		if strings.HasPrefix(expected.Type, "alloc_") {
			minimum = 10
		}
		if metric.Total <= 0 || metric.PositiveSamples < minimum || expected.Type == "samples" && metric.Total < 20 {
			s.Status = "undersampled"
		}
	}
	if len(p.Sample) == 0 {
		s.Status = "empty"
	}
	if s.Status != "valid" {
		s.Metrics = nil
	}
	return s
}

func aggregateMetric(p *profile.Profile, index int, sampleType profile.ValueType) (ProfileMetric, bool) {
	m := ProfileMetric{Type: sampleType.Type, Unit: sampleType.Unit}
	costs := make(map[string]*ProfileCost)
	for _, sample := range p.Sample {
		value := sample.Value[index]
		if value < 0 || m.Total > math.MaxInt64-value {
			return m, false
		}
		m.Total += value
		if value == 0 {
			continue
		}
		m.PositiveSamples++
		stack := []string{}
		for _, location := range sample.Location {
			if len(location.Line) == 0 {
				stack = append(stack, "[unknown]")
			}
			for _, line := range location.Line {
				if line.Function != nil {
					stack = append(stack, PublicFunctionName(line.Function.Name))
				}
			}
		}
		if len(stack) == 0 {
			stack = append(stack, "[unknown]")
		}
		seen := make(map[string]bool)
		for i, name := range stack {
			cost := costs[name]
			if cost == nil {
				cost = &ProfileCost{Function: name}
				costs[name] = cost
			}
			if i == 0 {
				cost.Flat += value
			}
			if !seen[name] {
				cost.Cumulative += value
				seen[name] = true
			}
		}
	}
	for _, cost := range costs {
		m.Top = append(m.Top, *cost)
	}
	sort.Slice(m.Top, func(i, j int) bool {
		if m.Top[i].Cumulative != m.Top[j].Cumulative {
			return m.Top[i].Cumulative > m.Top[j].Cumulative
		}
		if m.Top[i].Flat != m.Top[j].Flat {
			return m.Top[i].Flat > m.Top[j].Flat
		}
		return m.Top[i].Function < m.Top[j].Function
	})
	if len(m.Top) > 10 {
		m.Top = m.Top[:10]
	}
	return m, true
}

// PublicFunctionName restricts public costs to known source namespaces and
// symbol characters. Unknown names aggregate as [other]; paths are never used.
func PublicFunctionName(name string) string {
	if len(name) > 240 || strings.Contains(name, "..") {
		return "[other]"
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._()*[],-", r)) {
			return "[other]"
		}
	}
	for _, prefix := range []string{"github.com/asynkron/protoactor-go/", "main.", "runtime.", "internal/", "sync.", "sync/", "reflect.", "time.", "math/", "os.", "syscall."} {
		if strings.HasPrefix(name, prefix) {
			return name
		}
	}
	return "[other]"
}
