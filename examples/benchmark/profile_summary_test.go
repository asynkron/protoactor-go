package benchmark

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/pprof/profile"
)

// These fixtures encode independent costs, recursion, inline stacks and unsafe
// metadata. They are deterministic profiles, not copies of runtime captures.
func knownCPUProfile() *profile.Profile {
	leaf := &profile.Function{ID: 1, Name: "main.leaf", Filename: "C:/private/person/source.go"}
	root := &profile.Function{ID: 2, Name: "main.root"}
	unsafe := &profile.Function{ID: 3, Name: "/home/private/person/secret"}
	inline := &profile.Location{ID: 1, Line: []profile.Line{{Function: leaf}, {Function: root}}}
	recursive := &profile.Location{ID: 2, Line: []profile.Line{{Function: root}}}
	hidden := &profile.Location{ID: 3, Line: []profile.Line{{Function: unsafe}}}
	return &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		PeriodType: &profile.ValueType{Type: "cpu", Unit: "nanoseconds"}, Period: 10000000,
		Function: []*profile.Function{leaf, root, unsafe}, Location: []*profile.Location{inline, recursive, hidden},
		Comments: []string{"private machine"},
		Sample: []*profile.Sample{
			{Location: []*profile.Location{inline, recursive}, Value: []int64{12, 120000000}, Label: map[string][]string{"host": {"private machine"}}},
			{Location: []*profile.Location{hidden, recursive}, Value: []int64{8, 80000000}},
		},
	}
}

func writeKnownProfile(t *testing.T, p *profile.Profile) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "capture.pprof")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Write(file); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func linkedProfileManifest(t *testing.T, path, kind string) Manifest {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	manifest := Manifest{
		SchemaVersion: "protoactor.workload-run.v1", RunID: "0123456789abcdef0123456789abcdef", Mode: "profiling", Status: "success",
		Environment: Environment{GitSHA: strings.Repeat("a", 40), CPU: "private machine"},
		Config:      Config{Workload: "ping", Preset: "smoke", Size: 1, Parallelism: 1, Throughput: 300, Batch: 100, Mailbox: 110, GOMAXPROCS: 2, Repeats: 1, Timeout: 1000000000},
		Completed:   Work{RoundTrips: 1, Messages: 2},
		Samples:     []Sample{{Status: "success", Completed: Work{RoundTrips: 1, Messages: 2}}},
	}
	artifact := &ProfileArtifact{SchemaVersion: "protoactor.profile-artifact.v1", RunID: manifest.RunID, Revision: manifest.Environment.GitSHA,
		Kind: kind, Status: "captured", ArtifactSHA256: hex.EncodeToString(digest[:]), ArtifactBytes: int64(len(data)),
		Scope: collectorScope, Sampling: ProfileSampling{CPUHz: 100}}
	if kind == "memory" {
		artifact.Scope = memoryScope
		artifact.Sampling = ProfileSampling{MemoryRateBytes: 524288, HeapPoint: memoryHeapPoint}
	}
	if kind == "block" {
		artifact.Sampling = ProfileSampling{BlockRateNS: 1}
	}
	manifest.Profile = artifact
	return manifest
}

func summarizeKnownProfile(t *testing.T, p *profile.Profile, kind string) ProfileSummary {
	t.Helper()
	path := writeKnownProfile(t, p)
	return SummarizeProfile(path, linkedProfileManifest(t, path, kind))
}

func TestProfileSummaryKnownCostsAndPrivacy(t *testing.T) {
	path := writeKnownProfile(t, knownCPUProfile())
	manifest := linkedProfileManifest(t, path, "cpu")
	s := SummarizeProfile(path, manifest)
	if s.Status != "valid" || len(s.ArtifactSHA256) != 64 || s.ArtifactBytes <= 0 || len(s.Metrics) != 2 {
		t.Fatalf("capture rejected: %+v", s)
	}
	if s.RunID != manifest.RunID || s.Revision != manifest.Environment.GitSHA ||
		s.ArtifactSHA256 != manifest.Profile.ArtifactSHA256 || s.ArtifactBytes != manifest.Profile.ArtifactBytes ||
		s.Scope != collectorScope || s.Sampling.CPUHz != 100 || s.Sampling.Period != 10000000 {
		t.Fatalf("summary lost original capture linkage: %+v", s)
	}
	for i, wantTotal := range []int64{20, 200000000} {
		metric := s.Metrics[i]
		if metric.Total != wantTotal || metric.PositiveSamples != 2 || len(metric.Top) != 3 {
			t.Fatalf("incorrect total or aggregation: %+v", metric)
		}
		want := []ProfileCost{{Function: "main.root", Flat: 0, Cumulative: wantTotal}, {Function: "main.leaf", Flat: wantTotal * 3 / 5, Cumulative: wantTotal * 3 / 5}, {Function: "[other]", Flat: wantTotal * 2 / 5, Cumulative: wantTotal * 2 / 5}}
		for j, cost := range want {
			if metric.Top[j] != cost {
				t.Fatalf("incorrect flat/cumulative (including recursion): %+v want %+v", metric.Top, want)
			}
		}
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"person", "private", "source.go", "host", "Label", "Filename"} {
		if strings.Contains(string(encoded), private) {
			t.Fatalf("summary leaked %q", private)
		}
	}
	// Preset CLI manifests contain the analyzed summary. Standalone analysis
	// must recompute from bytes while preserving the supplied manifest.
	manifest.Profile = &s
	s.Metrics[0].Total = 1
	reanalyzed := SummarizeProfile(path, manifest)
	if reanalyzed.Status != "valid" || reanalyzed.Metrics[0].Total != 20 || s.Metrics[0].Total != 1 {
		t.Fatalf("reanalyzed summary trusted or mutated prior costs: %+v", reanalyzed)
	}
}

func TestFinalizationFailureRejectsEvenAnOtherwiseValidArtifact(t *testing.T) {
	path := writeKnownProfile(t, knownMemoryProfile())
	// An existing valid artifact must not hide a new collector write failure.
	file, err := os.Open(path) // Read-only: all collector writes fail.
	if err != nil {
		t.Fatal(err)
	}
	capture := &profileCapture{output: file, path: file.Name(), kind: "memory", writer: &captureWriter{destination: file, digest: sha256.New()}}
	if err := capture.start(); err != nil {
		t.Fatal(err)
	}
	s := capture.finish("0123456789abcdef0123456789abcdef", strings.Repeat("a", 40))
	if s.Status != "capture_failed" || s.Metrics != nil {
		t.Fatalf("failed finalization accepted: %+v", s)
	}
}

func TestUnsymbolizedLeafDoesNotChargeItsKnownCaller(t *testing.T) {
	p := knownCPUProfile()
	// An unsymbolized location has no lines. A line with a nil function is
	// malformed pprof and belongs to the corrupt-input cases below.
	unknown := &profile.Location{ID: 4}
	p.Location = append(p.Location, unknown)
	p.Sample[0].Location = []*profile.Location{unknown, p.Location[1]}
	s := summarizeKnownProfile(t, p, "cpu")
	if s.Status != "valid" {
		t.Fatalf("capture rejected: %+v", s)
	}
	if got := s.Metrics[0].Top[0]; got != (ProfileCost{Function: "main.root", Flat: 0, Cumulative: 20}) {
		t.Fatalf("unknown leaf charged to caller: %+v", got)
	}
	if got := s.Metrics[0].Top[1]; got != (ProfileCost{Function: "[unknown]", Flat: 12, Cumulative: 12}) {
		t.Fatalf("unknown cost lost: %+v", got)
	}
}

func knownMemoryProfile() *profile.Profile {
	p := knownCPUProfile()
	p.SampleType = []*profile.ValueType{{Type: "alloc_objects", Unit: "count"}, {Type: "alloc_space", Unit: "bytes"}, {Type: "inuse_objects", Unit: "count"}, {Type: "inuse_space", Unit: "bytes"}}
	p.PeriodType, p.Period = &profile.ValueType{Type: "space", Unit: "bytes"}, 524288
	p.Sample = nil
	for range 10 {
		p.Sample = append(p.Sample, &profile.Sample{Location: []*profile.Location{p.Location[0]}, Value: []int64{3, 600, 1, 200}})
	}
	return p
}

func TestProfileSummarySeparatesLifetimeAllocationAndLiveHeap(t *testing.T) {
	p := knownMemoryProfile()
	s := summarizeKnownProfile(t, p, "memory")
	if s.Status != "valid" || len(s.Metrics) != 4 {
		t.Fatalf("heap rejected: %+v", s)
	}
	for i, total := range []int64{30, 6000, 10, 2000} {
		if s.Metrics[i].Type != p.SampleType[i].Type || s.Metrics[i].Unit != p.SampleType[i].Unit || s.Metrics[i].Total != total {
			t.Fatalf("allocation and in-use conflated: %+v", s.Metrics)
		}
	}
	for _, liveEmpty := range []bool{false, true} {
		p := knownMemoryProfile()
		if liveEmpty {
			for _, sample := range p.Sample {
				sample.Value[2], sample.Value[3] = 0, 0
			}
		} else {
			p.Sample = p.Sample[:9]
		}
		if s := summarizeKnownProfile(t, p, "memory"); s.Status != "undersampled" || s.Metrics != nil {
			t.Fatalf("insufficient allocation/live heap published costs: %+v", s)
		}
	}
}

func TestInvalidProfilesNeverPublishZeroCostMetrics(t *testing.T) {
	for _, test := range []struct {
		name, status string
		change       func(*profile.Profile)
	}{
		{"empty", "empty", func(p *profile.Profile) { p.Sample = nil }},
		{"no positive samples", "undersampled", func(p *profile.Profile) { p.Sample[0].Value = []int64{0, 0}; p.Sample[1].Value = []int64{0, 0} }},
		{"too few CPU samples", "undersampled", func(p *profile.Profile) {
			p.Sample[0].Value = []int64{1, 10000000}
			p.Sample[1].Value = []int64{1, 10000000}
		}},
		{"inconsistent CPU time", "corrupt", func(p *profile.Profile) { p.Sample[0].Value[1]++ }},
		{"negative", "corrupt", func(p *profile.Profile) { p.Sample[0].Value[0] = -1 }},
		{"nil line function", "corrupt", func(p *profile.Profile) { p.Location[0].Line[0].Function = nil }},
		{"overflow", "corrupt", func(p *profile.Profile) { p.Sample[0].Value[0] = 9223372036854775807 }},
		{"wrong unit", "corrupt", func(p *profile.Profile) { p.SampleType[1].Unit = "bytes" }},
		{"unexpected sample type", "corrupt", func(p *profile.Profile) { p.SampleType[0].Type = "private machine" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := knownCPUProfile()
			test.change(p)
			s := summarizeKnownProfile(t, p, "cpu")
			if s.Status != test.status || s.Metrics != nil {
				t.Fatalf("invalid profile published costs: %+v", s)
			}
		})
	}
	for _, test := range []struct{ name, data, status string }{{"corrupt", "not a profile", "corrupt"}, {"empty file", "", "empty"}} {
		path := filepath.Join(t.TempDir(), "capture.pprof")
		if err := os.WriteFile(path, []byte(test.data), 0o600); err != nil {
			t.Fatal(err)
		}
		manifest := linkedProfileManifest(t, path, "cpu")
		if test.data == "" {
			manifest.Profile.ArtifactBytes = 1 // A previously finalized file has been truncated.
		}
		s := SummarizeProfile(path, manifest)
		if s.Status != test.status || s.Metrics != nil {
			t.Fatalf("%s published costs: %+v", test.name, s)
		}
	}
	manifest := linkedProfileManifest(t, writeKnownProfile(t, knownCPUProfile()), "cpu")
	if s := SummarizeProfile(filepath.Join(t.TempDir(), "absent"), manifest); s.Status != "missing" || s.Metrics != nil {
		t.Fatalf("missing profile published costs: %+v", s)
	}
}

func TestProfileSummaryRejectsUnlinkedOrFailedEvidence(t *testing.T) {
	path := writeKnownProfile(t, knownCPUProfile())
	for _, test := range []struct {
		name, status string
		change       func(*Manifest)
	}{
		{"missing artifact metadata", "invalid_manifest", func(m *Manifest) { m.Profile = nil }},
		{"old manifest", "invalid_manifest", func(m *Manifest) { m.SchemaVersion = "unknown" }},
		{"old artifact schema", "invalid_manifest", func(m *Manifest) { m.Profile.SchemaVersion = "unknown" }},
		{"baseline", "invalid_manifest", func(m *Manifest) { m.Mode = "baseline" }},
		{"run mismatch", "invalid_manifest", func(m *Manifest) { m.Profile.RunID = strings.Repeat("b", 32) }},
		{"revision mismatch", "invalid_manifest", func(m *Manifest) { m.Profile.Revision = strings.Repeat("b", 40) }},
		{"unsafe identity", "invalid_manifest", func(m *Manifest) { m.RunID = "/private/machine"; m.Profile.RunID = m.RunID }},
		{"unsafe revision", "invalid_manifest", func(m *Manifest) {
			m.Environment.GitSHA = "C:/private/machine"
			m.Profile.Revision = m.Environment.GitSHA
		}},
		{"failed run", "workload_failed", func(m *Manifest) { m.Status = "failed"; m.Error = "/private/machine" }},
		{"contradictory success", "invalid_manifest", func(m *Manifest) { m.Error = "/private/machine" }},
		{"missing work", "invalid_manifest", func(m *Manifest) { m.Samples = nil }},
		{"failed iteration", "invalid_manifest", func(m *Manifest) { m.Samples[0].Status = "failed" }},
		{"incomplete work", "invalid_manifest", func(m *Manifest) { m.Completed.RoundTrips-- }},
		{"finalization failed", "capture_failed", func(m *Manifest) { m.Profile.Status = "capture_failed" }},
		{"failed source check", "workload_failed", func(m *Manifest) { m.Profile.Status = "workload_failed" }},
		{"failed output", "output_failed", func(m *Manifest) { m.Profile.Status = "output_failed" }},
		{"unknown status", "invalid_manifest", func(m *Manifest) { m.Profile.Status = "/private/machine" }},
		{"unknown kind", "unsupported", func(m *Manifest) { m.Profile.Kind = "/private/machine" }},
		{"scope injection", "invalid_manifest", func(m *Manifest) { m.Profile.Scope = "/private/machine" }},
		{"sampling injection", "invalid_manifest", func(m *Manifest) { m.Profile.Sampling.HeapPoint = "/private/machine" }},
		{"mixed collectors", "invalid_manifest", func(m *Manifest) { m.Profile.Sampling.MemoryRateBytes = 524288 }},
		{"missing sampler", "invalid_manifest", func(m *Manifest) { m.Profile.Sampling.CPUHz = 0 }},
		{"invalid digest", "invalid_manifest", func(m *Manifest) { m.Profile.ArtifactSHA256 = "/private/machine" }},
		{"digest mismatch", "artifact_mismatch", func(m *Manifest) { m.Profile.ArtifactSHA256 = strings.Repeat("0", 64) }},
		{"byte mismatch", "artifact_mismatch", func(m *Manifest) { m.Profile.ArtifactBytes++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			manifest := linkedProfileManifest(t, path, "cpu")
			test.change(&manifest)
			s := SummarizeProfile(path, manifest)
			if s.Status != test.status || s.Metrics != nil {
				t.Fatalf("untrustworthy evidence accepted: %+v", s)
			}
			encoded, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "machine") {
				t.Fatalf("rejection leaked private input: %s", encoded)
			}
		})
	}
}

func TestProfileSummaryChecksRecordedSamplingAndType(t *testing.T) {
	for _, kind := range []string{"cpu", "memory", "block"} {
		t.Run(kind, func(t *testing.T) {
			p := knownCPUProfile()
			if kind == "memory" {
				p = knownMemoryProfile()
			}
			if kind == "block" {
				p.SampleType = []*profile.ValueType{{Type: "contentions", Unit: "count"}, {Type: "delay", Unit: "nanoseconds"}}
				p.PeriodType, p.Period = &profile.ValueType{Type: "contentions", Unit: "count"}, 1
			}
			if s := summarizeKnownProfile(t, p, kind); s.Status != "valid" {
				t.Fatalf("matching native sampler rejected: %+v", s)
			}
			p.Period++
			if s := summarizeKnownProfile(t, p, kind); s.Status != "sampling_mismatch" || s.Metrics != nil {
				t.Fatalf("sampler mismatch accepted: %+v", s)
			}
		})
	}
	if s := summarizeKnownProfile(t, knownMemoryProfile(), "cpu"); s.Status != "corrupt" || s.Metrics != nil {
		t.Fatalf("memory artifact accepted as CPU: %+v", s)
	}
}

func TestProfileSummaryBoundsEncodedAndDecodedInput(t *testing.T) {
	path := writeKnownProfile(t, knownCPUProfile())
	manifest := linkedProfileManifest(t, path, "cpu")
	if err := os.Truncate(path, profileByteLimit+1); err != nil {
		t.Fatal(err)
	}
	if s := SummarizeProfile(path, manifest); s.Status != "unavailable" || s.Metrics != nil {
		t.Fatalf("oversized raw artifact accepted: %+v", s)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	chunk := make([]byte, 1<<20)
	for range 65 {
		if _, err := writer.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, compressed.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest = linkedProfileManifest(t, path, "cpu")
	if s := SummarizeProfile(path, manifest); s.Status != "unavailable" || s.Metrics != nil {
		t.Fatalf("oversized decoded artifact accepted: %+v", s)
	}
}

func TestProfileSummaryRedactsPathShapedFunctionNames(t *testing.T) {
	p := knownCPUProfile()
	for _, name := range []string{"main./home/private/machine", "runtime.C:/private/machine", "github.com/asynkron/protoactor-go/actor/../../private.machine", "main.secret.go", "other-host.private", "main.\nprivate"} {
		p.Function[0].Name = name
		s := summarizeKnownProfile(t, p, "cpu")
		if s.Status != "valid" {
			t.Fatalf("redacted profile rejected: %+v", s)
		}
		encoded, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"private", "machine", "secret.go", "other-host"} {
			if strings.Contains(string(encoded), secret) {
				t.Fatalf("function name leaked: %s", encoded)
			}
		}
	}
}
