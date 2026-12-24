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
	"sort"
	"strings"

	"github.com/google/pprof/profile"
)

const profileByteLimit = 64 << 20

// ProfileSummary contains only public-safe evidence from a linked artifact.
// Invalid or insufficient inputs never publish costs. Source identity is the
// capture manifest's attestation, not the revision of the analysis executable.
type ProfileSummary struct {
	SchemaVersion  string                  `json:"schema_version"`
	RunID          string                  `json:"run_id,omitempty"`
	Revision       string                  `json:"git_sha,omitempty"`
	Kind           string                  `json:"kind,omitempty"`
	Status         string                  `json:"status"`
	ArtifactSHA256 string                  `json:"artifact_sha256,omitempty"`
	ArtifactBytes  int64                   `json:"artifact_bytes,omitempty"`
	Scope          string                  `json:"scope,omitempty"`
	Sampling       ProfileAnalysisSampling `json:"sampling"`
	Metrics        []ProfileMetric         `json:"metrics,omitempty"`
}

// ProfileSampling records collector settings and, for analyzed summaries, the
// actual profile period. Capture artifacts omit the parsed period fields.
type ProfileSampling struct {
	CPUHz           int    `json:"cpu_hz,omitempty"`
	MemoryRateBytes int    `json:"memory_rate_bytes,omitempty"`
	BlockRateNS     int    `json:"block_rate_ns,omitempty"`
	HeapPoint       string `json:"heap_point,omitempty"`
	PeriodType      string `json:"period_type,omitempty"`
	PeriodUnit      string `json:"period_unit,omitempty"`
	Period          int64  `json:"period,omitempty"`
}

// ProfileAnalysisSampling is the shared sampling transport with parsed periods.
// Capture artifacts continue to omit those fields.
type ProfileAnalysisSampling = ProfileSampling

// SummarizeProfile analyzes existing finalized bytes against their original
// manifest, independently of capture execution. It accepts only the native
// linked-capture vocabulary, checks digest/size and sampling consistency, and
// never exposes paths or raw input errors. Callers must also retain the capture
// process's successful exit receipt: a manifest is an attestation, not a signature.
func SummarizeProfile(path string, manifest Manifest) ProfileSummary {
	s := ProfileSummary{SchemaVersion: "protoactor.profile-summary.v1", Status: "invalid_manifest"}
	artifact := manifest.Profile
	// Preset runs now emit analyzed summaries. Reanalysis still checks the
	// original capture metadata and bytes, ignoring previously published costs.
	if artifact != nil && artifact.SchemaVersion == "protoactor.profile-summary.v1" && artifact.Status == "valid" {
		captured := *artifact
		sampling := captured.Sampling
		periodType, periodUnit, period := "cpu", "nanoseconds", int64(10000000)
		if captured.Kind == "memory" {
			periodType, periodUnit, period = "space", "bytes", int64(sampling.MemoryRateBytes)
		} else if captured.Kind == "block" {
			periodType, periodUnit, period = "contentions", "count", 1
		}
		if sampling.PeriodType != periodType || sampling.PeriodUnit != periodUnit || sampling.Period != period {
			s.Status = "sampling_mismatch"
			return s
		}
		captured.SchemaVersion, captured.Status, captured.Metrics = "protoactor.profile-artifact.v1", "captured", nil
		captured.Sampling.PeriodType, captured.Sampling.PeriodUnit, captured.Sampling.Period = "", "", 0
		artifact = &captured
	}
	if manifest.SchemaVersion != "protoactor.workload-run.v1" || manifest.Mode != "profiling" || artifact == nil ||
		artifact.SchemaVersion != "protoactor.profile-artifact.v1" || !validHex(manifest.RunID, 16) ||
		!validHex(manifest.Environment.GitSHA, 20) && !validHex(manifest.Environment.GitSHA, 32) ||
		artifact.RunID != manifest.RunID || artifact.Revision != manifest.Environment.GitSHA {
		return s
	}
	if artifact.Kind != "cpu" && artifact.Kind != "memory" && artifact.Kind != "block" {
		s.Status = "unsupported"
		return s
	}
	if manifest.Status == "failed" {
		s.Status = "workload_failed"
		return s
	}
	if manifest.Status != "success" || manifest.Error != "" || !completeProfileRun(manifest) {
		return s
	}
	switch artifact.Status {
	case "capture_failed", "workload_failed", "output_failed":
		s.Status = artifact.Status
		return s
	case "captured":
	default:
		return s
	}
	if !validHex(artifact.ArtifactSHA256, 32) || artifact.ArtifactBytes <= 0 || !validProfileSampling(*artifact) {
		return s
	}
	s.RunID, s.Revision, s.Kind = manifest.RunID, artifact.Revision, artifact.Kind
	s.Scope, s.Sampling = artifact.Scope, artifact.Sampling
	s.Status = "missing"
	file, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.Status = "unavailable"
		}
		return s
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > profileByteLimit {
		s.Status = "unavailable"
		return s
	}
	data, err := io.ReadAll(io.LimitReader(file, profileByteLimit+1))
	if err != nil || len(data) > profileByteLimit {
		s.Status = "unavailable"
		return s
	}
	if len(data) == 0 {
		s.Status = "empty"
		return s
	}
	digest := sha256.Sum256(data)
	s.ArtifactSHA256, s.ArtifactBytes = hex.EncodeToString(digest[:]), int64(len(data))
	if s.ArtifactSHA256 != artifact.ArtifactSHA256 || s.ArtifactBytes != artifact.ArtifactBytes {
		s.Status = "artifact_mismatch"
		return s
	}
	// Bound decoded protobuf too, including concatenated gzip members. Accept
	// native protobuf only; legacy text/binary formats need separate provenance.
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		reader, zipErr := gzip.NewReader(bytes.NewReader(data))
		if zipErr != nil {
			s.Status = "corrupt"
			return s
		}
		data, err = io.ReadAll(io.LimitReader(reader, profileByteLimit+1))
		err = errors.Join(err, reader.Close())
		if err != nil {
			s.Status = "corrupt"
			return s
		}
		if len(data) > profileByteLimit {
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

func completeProfileRun(manifest Manifest) bool {
	want, err := manifest.Config.Expected()
	if err != nil || len(manifest.Warmup) != manifest.Config.Warmup || len(manifest.Samples) != manifest.Config.Repeats || manifest.Telemetry != nil {
		return false
	}
	var completed Work
	for _, samples := range [][]Sample{manifest.Warmup, manifest.Samples} {
		for _, sample := range samples {
			if sample.Status != "success" || sample.Completed != want {
				return false
			}
		}
	}
	for _, sample := range manifest.Samples {
		completed.Add(sample.Completed)
	}
	return completed == manifest.Completed
}

func validProfileSampling(artifact ProfileArtifact) bool {
	sampling := artifact.Sampling
	switch artifact.Kind {
	case "cpu":
		return artifact.Scope == collectorScope && sampling == (ProfileSampling{CPUHz: 100})
	case "memory":
		return artifact.Scope == memoryScope && sampling.MemoryRateBytes > 0 &&
			sampling == (ProfileSampling{MemoryRateBytes: sampling.MemoryRateBytes, HeapPoint: memoryHeapPoint})
	case "block":
		return artifact.Scope == collectorScope && sampling == (ProfileSampling{BlockRateNS: 1})
	}
	return false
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
	if s.Kind == "cpu" && p.Period != 1000000000/int64(s.Sampling.CPUHz) ||
		s.Kind == "memory" && p.Period != int64(s.Sampling.MemoryRateBytes) ||
		s.Kind == "block" && p.Period != int64(s.Sampling.BlockRateNS) {
		s.Status = "sampling_mismatch"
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
	if s.Kind == "cpu" {
		for _, sample := range p.Sample {
			if sample.Value[0] < 0 || sample.Value[0] > math.MaxInt64/p.Period || sample.Value[1] != sample.Value[0]*p.Period {
				s.Status = "corrupt"
				return s
			}
		}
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
		// These are conservative reporting floors, not confidence intervals.
		// Heap entries are aggregated stack records, not independent samples.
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
				name := "[unknown]"
				if line.Function != nil {
					name = PublicFunctionName(line.Function.Name)
				}
				stack = append(stack, name)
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
	if len(name) > 240 || strings.Contains(name, "..") || strings.HasSuffix(name, ".go") || strings.Contains(name, "//") {
		return "[other]"
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._()*[],-", r)) {
			return "[other]"
		}
	}
	// Slashes belong to import paths, before the package/symbol separator.
	// Reject path-shaped suffixes even under an otherwise accepted prefix.
	path := name
	if strings.HasPrefix(path, "github.com/asynkron/protoactor-go/") {
		path = strings.TrimPrefix(path, "github.com/asynkron/protoactor-go/")
	}
	separator := strings.IndexByte(path, '.')
	if separator <= 0 || strings.Contains(path[separator:], "/") {
		return "[other]"
	}
	for _, prefix := range []string{"github.com/asynkron/protoactor-go/", "main.", "runtime.", "internal/", "sync.", "sync/", "reflect.", "time.", "math/", "os.", "syscall."} {
		if strings.HasPrefix(name, prefix) {
			return name
		}
	}
	return "[other]"
}
