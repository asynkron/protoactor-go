package benchmark

import (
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

func TestProfileSummaryKnownCostsAndPrivacy(t *testing.T) {
	s := SummarizeProfile(writeKnownProfile(t, knownCPUProfile()), "cpu")
	if s.Status != "valid" || len(s.ArtifactSHA256) != 64 || s.ArtifactBytes <= 0 || len(s.Metrics) != 2 {
		t.Fatalf("capture rejected: %+v", s)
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
}

func TestUnsymbolizedLeafDoesNotChargeItsKnownCaller(t *testing.T) {
	p := knownCPUProfile()
	unknown := &profile.Location{ID: 4}
	p.Location = append(p.Location, unknown)
	p.Sample[0].Location = []*profile.Location{unknown, p.Location[1]}
	s := SummarizeProfile(writeKnownProfile(t, p), "cpu")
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
	s := SummarizeProfile(writeKnownProfile(t, p), "memory")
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
		if s := SummarizeProfile(writeKnownProfile(t, p), "memory"); s.Status != "undersampled" || s.Metrics != nil {
			t.Fatalf("insufficient allocation/live heap published costs: %+v", s)
		}
	}
}

func TestFinalizationFailureRejectsEvenAnOtherwiseValidArtifact(t *testing.T) {
	path := writeKnownProfile(t, knownMemoryProfile())
	// An existing valid artifact must not hide a new collector write failure.
	file, err := os.Open(path) // Read-only: all collector writes fail.
	if err != nil {
		t.Fatal(err)
	}
	capture := &profileCapture{file: file, kind: "memory", writer: &captureWriter{destination: file}}
	if err := capture.start(); err != nil {
		t.Fatal(err)
	}
	s := capture.finish("0123456789abcdef0123456789abcdef", strings.Repeat("a", 40))
	if s.Status != "capture_failed" || s.Metrics != nil {
		t.Fatalf("failed finalization accepted: %+v", s)
	}
}

func TestInvalidProfilesNeverPublishZeroCostMetrics(t *testing.T) {
	for _, test := range []struct {
		name, status string
		change       func(*profile.Profile)
	}{
		{"empty", "empty", func(p *profile.Profile) { p.Sample = nil }},
		{"no positive samples", "undersampled", func(p *profile.Profile) { p.Sample[0].Value = []int64{0, 0}; p.Sample[1].Value = []int64{0, 0} }},
		{"too few CPU samples", "undersampled", func(p *profile.Profile) { p.Sample[0].Value[0] = 1; p.Sample[1].Value[0] = 1 }},
		{"negative", "corrupt", func(p *profile.Profile) { p.Sample[0].Value[0] = -1 }},
		{"overflow", "corrupt", func(p *profile.Profile) { p.Sample[0].Value[0] = 9223372036854775807 }},
		{"wrong unit", "corrupt", func(p *profile.Profile) { p.SampleType[1].Unit = "bytes" }},
		{"unexpected sample type", "corrupt", func(p *profile.Profile) { p.SampleType[0].Type = "private machine" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := knownCPUProfile()
			test.change(p)
			s := SummarizeProfile(writeKnownProfile(t, p), "cpu")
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
		s := SummarizeProfile(path, "cpu")
		if s.Status != test.status || s.Metrics != nil {
			t.Fatalf("%s published costs: %+v", test.name, s)
		}
	}
	if s := SummarizeProfile(filepath.Join(t.TempDir(), "absent"), "cpu"); s.Status != "missing" || s.Metrics != nil {
		t.Fatalf("missing profile published costs: %+v", s)
	}
}

func TestProfileOutputAndCollectorSelection(t *testing.T) {
	root := t.TempDir()
	if _, err := prepareCapture(root, ProfileOptions{CPUPath: "cpu", MemoryPath: "heap"}); err == nil {
		t.Fatal("combined collectors accepted")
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
	if c, err := prepareCapture(root, ProfileOptions{}); err != nil || c != nil {
		t.Fatal("baseline installed a collector")
	}
}
