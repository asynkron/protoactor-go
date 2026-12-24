package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asynkron/protoactor-go/examples/benchmark"
	"github.com/google/pprof/profile"
)

func TestProfileEvidenceRetainsCompletePayloadAndFileIdentity(t *testing.T) {
	_, summary := reconciliationFixture("cpu")
	var varied []byte
	for index := range 256 {
		digest := sha256.Sum256([]byte(fmt.Sprint(index)))
		varied = append(varied, digest[:]...)
	}
	evidence := []profileEvidence{{
		Command:  []string{"ping-benchmark", "-cpuprofile=<private-profile>"},
		Manifest: benchmark.Manifest{RunID: strings.Repeat("a", 32), Profile: &summary},
		Top:      []string{strings.Repeat("sanitized pprof table ", 1000) + base64.StdEncoding.EncodeToString(varied)}, Reconciled: true,
		Invalid:  []invalidProfileEvidence{{Case: "missing", Status: "missing", CostsOmitted: true}},
		Findings: []string{"main.root ranks first by cumulative cost"},
	}}
	directory := t.TempDir()
	var output bytes.Buffer
	if err := writeProfileEvidence(directory, evidence, &output); err != nil {
		t.Fatal(err)
	}
	const prefix = "Profile acceptance evidence gzip part "
	if !strings.HasPrefix(output.String(), prefix) || strings.Contains(output.String(), directory) {
		t.Fatal("receipt missing or exposed local evidence directory")
	}
	var receipt struct {
		File     string          `json:"file"`
		SHA256   string          `json:"sha256"`
		Bytes    int             `json:"bytes"`
		Evidence json.RawMessage `json:"evidence"`
	}
	var reconstructed bytes.Buffer
	if output.Len() > 24*1024 {
		t.Fatal("complete evidence exceeds retained transport budget")
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) < 2 {
		t.Fatal("fixture did not exercise ordered multipart retention")
	}
	for index, line := range lines {
		if len(line) > 3000 {
			t.Fatal("evidence line exceeds bounded transport size")
		}
		header := fmt.Sprintf("%s%d/%d: ", prefix, index+1, len(lines))
		if !strings.HasPrefix(line, header) {
			t.Fatal("evidence parts missing or out of order")
		}
		chunk, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, header))
		if err != nil {
			t.Fatal(err)
		}
		reconstructed.Write(chunk)
	}
	unzipper, err := gzip.NewReader(&reconstructed)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(unzipper)
	if err != nil {
		t.Fatal(err)
	}
	if err := unzipper.Close(); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(decoded, &receipt); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(receipt.File) != receipt.File || !strings.HasPrefix(receipt.File, "actor-profiles-") {
		t.Fatal("receipt did not identify a safe evidence filename")
	}
	data, err := os.ReadFile(filepath.Join(directory, receipt.File))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	if receipt.Bytes != len(data) || receipt.SHA256 != hex.EncodeToString(digest[:]) || !bytes.Equal(bytes.TrimSpace(data), receipt.Evidence) {
		t.Fatal("retained log payload does not match identified artifact bytes")
	}
	var retained []profileEvidence
	if err := json.Unmarshal(receipt.Evidence, &retained); err != nil {
		t.Fatal(err)
	}
	if len(retained) != 1 || retained[0].Manifest.RunID != evidence[0].Manifest.RunID || retained[0].Manifest.Profile == nil || len(retained[0].Manifest.Profile.Metrics) != 2 || retained[0].Manifest.Profile.Metrics[0].Total != 20 ||
		!retained[0].Reconciled || len(retained[0].Top) != 1 || retained[0].Top[0] != evidence[0].Top[0] || len(retained[0].Findings) != 1 || len(retained[0].Invalid) != 1 || !retained[0].Invalid[0].CostsOmitted {
		t.Fatal("retained evidence lost capture identity, costs or acceptance receipts")
	}
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	if err := writeProfileEvidence(t.TempDir(), evidence, writer); err == nil {
		t.Fatal("failed log retention accepted")
	}
}

func TestProfileEvidenceRejectsOversizedTransportWithoutPartialOutput(t *testing.T) {
	// Deterministic high-entropy fixture prevents compression from hiding a
	// transport overflow. No fields may be silently dropped to fit the budget.
	var data []byte
	for index := range 2048 {
		digest := sha256.Sum256([]byte(fmt.Sprint(index)))
		data = append(data, digest[:]...)
	}
	evidence := []profileEvidence{{Top: []string{base64.StdEncoding.EncodeToString(data)}}}
	var output bytes.Buffer
	err := writeProfileEvidence(t.TempDir(), evidence, &output)
	if err == nil || !strings.Contains(err.Error(), "transport budget") || output.Len() != 0 {
		t.Fatal("oversized receipt accepted or partially published")
	}
}

func TestPublicPprofTopDropsIdentifyingMetadataAndDiagnostics(t *testing.T) {
	private := []byte(`File: C:\private\person\benchmark.exe
Build ID: private-machine
Time: private-time
Type: cpu
Showing nodes accounting for 200ns of 200ns total
     flat flat% sum% cum cum%
    120ns 60% 60% 200ns 100% main.work (inline)
     80ns 40% 100% 80ns 40% /home/private/person/secret
malformed diagnostics from private-machine
`)
	top, err := sanitizeProfileTop(private, benchmark.ProfileMetric{Type: "cpu", Unit: "nanoseconds", Total: 200})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(top, "120ns 60% 60% 200ns 100% main.work") || !strings.Contains(top, "80ns 40% 100% 80ns 40% [other]") || !strings.Contains(top, "exact total: 200") {
		t.Fatalf("numeric costs or sanitized functions missing: %s", top)
	}
	for _, value := range []string{"person", "machine", "private-time", "benchmark.exe", "diagnostics"} {
		if strings.Contains(top, value) {
			t.Fatalf("pprof output leaked %q", value)
		}
	}
	if _, err := sanitizeProfileTop([]byte("no usable rows"), benchmark.ProfileMetric{}); err == nil {
		t.Fatal("empty pprof top accepted")
	}
}

// Costs below are specified independently of the summary producer: recursion
// contributes once, inline leaf owns flat cost, and unknown stacks keep cost.
func reconciliationFixture(kind string) (*profile.Profile, benchmark.ProfileSummary) {
	leaf := &profile.Function{ID: 1, Name: "main.leaf"}
	root := &profile.Function{ID: 2, Name: "main.root"}
	inline := &profile.Location{ID: 1, Line: []profile.Line{{Function: leaf}, {Function: root}}}
	recursive := &profile.Location{ID: 2, Line: []profile.Line{{Function: root}}}
	unknown := &profile.Location{ID: 3}
	parsed := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		PeriodType: &profile.ValueType{Type: "cpu", Unit: "nanoseconds"}, Period: 10000000,
		Function: []*profile.Function{leaf, root}, Location: []*profile.Location{inline, recursive, unknown},
		Sample: []*profile.Sample{
			{Location: []*profile.Location{inline, recursive}, Value: []int64{12, 120000000}},
			{Location: []*profile.Location{unknown, recursive}, Value: []int64{5, 50000000}},
			{Value: []int64{3, 30000000}},
		},
	}
	summary := benchmark.ProfileSummary{SchemaVersion: "protoactor.profile-summary.v1", Kind: kind, Status: "valid",
		Sampling: benchmark.ProfileSampling{CPUHz: 100, PeriodType: "cpu", PeriodUnit: "nanoseconds", Period: 10000000}}
	for index, total := range []int64{20, 200000000} {
		summary.Metrics = append(summary.Metrics, benchmark.ProfileMetric{Type: parsed.SampleType[index].Type, Unit: parsed.SampleType[index].Unit, Total: total, PositiveSamples: 3,
			Top: []benchmark.ProfileCost{{Function: "main.root", Cumulative: total * 17 / 20}, {Function: "main.leaf", Flat: total * 12 / 20, Cumulative: total * 12 / 20}, {Function: "[unknown]", Flat: total * 8 / 20, Cumulative: total * 8 / 20}}})
	}
	if kind == "block" {
		parsed.SampleType = []*profile.ValueType{{Type: "contentions", Unit: "count"}, {Type: "delay", Unit: "nanoseconds"}}
		parsed.PeriodType, parsed.Period = &profile.ValueType{Type: "contentions", Unit: "count"}, 1
		summary.Sampling = benchmark.ProfileSampling{BlockRateNS: 1, PeriodType: "contentions", PeriodUnit: "count", Period: 1}
		summary.Metrics[0].Type, summary.Metrics[1].Type = "contentions", "delay"
	}
	if kind == "memory" {
		parsed.SampleType = []*profile.ValueType{{Type: "alloc_objects", Unit: "count"}, {Type: "alloc_space", Unit: "bytes"}, {Type: "inuse_objects", Unit: "count"}, {Type: "inuse_space", Unit: "bytes"}}
		parsed.PeriodType, parsed.Period = &profile.ValueType{Type: "space", Unit: "bytes"}, 524288
		parsed.Sample = nil
		for index := range 10 {
			location := inline
			if index%2 == 0 {
				location = unknown
			}
			parsed.Sample = append(parsed.Sample, &profile.Sample{Location: []*profile.Location{location, recursive}, Value: []int64{3, 600, 1, 200}})
		}
		summary.Sampling = benchmark.ProfileSampling{MemoryRateBytes: 524288, HeapPoint: "after all iterations and joined cleanup; forced GC; before artifact hashing and manifest encoding", PeriodType: "space", PeriodUnit: "bytes", Period: 524288}
		summary.Metrics = nil
		for index, total := range []int64{30, 6000, 10, 2000} {
			summary.Metrics = append(summary.Metrics, benchmark.ProfileMetric{Type: parsed.SampleType[index].Type, Unit: parsed.SampleType[index].Unit, Total: total, PositiveSamples: 10,
				Top: []benchmark.ProfileCost{{Function: "main.root", Cumulative: total}, {Function: "[unknown]", Flat: total / 2, Cumulative: total / 2}, {Function: "main.leaf", Flat: total / 2, Cumulative: total / 2}}})
		}
	}
	return parsed, summary
}

func writeReconciliationProfile(t *testing.T, parsed *profile.Profile, summary *benchmark.ProfileSummary) string {
	t.Helper()
	var data bytes.Buffer
	if err := parsed.Write(&data); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data.Bytes())
	summary.ArtifactSHA256, summary.ArtifactBytes = hex.EncodeToString(digest[:]), int64(data.Len())
	path := filepath.Join(t.TempDir(), "capture.pprof")
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProfileReconciliationRejectsAlteredEvidence(t *testing.T) {
	for _, kind := range []string{"cpu", "memory", "block"} {
		t.Run(kind, func(t *testing.T) {
			parsed, summary := reconciliationFixture(kind)
			path := writeReconciliationProfile(t, parsed, &summary)
			if err := reconcileProfile(path, summary); err != nil {
				t.Fatalf("independently specified costs rejected: %v", err)
			}
			for _, mutation := range []struct {
				name   string
				change func(*benchmark.ProfileSummary)
			}{
				{"digest", func(s *benchmark.ProfileSummary) { s.ArtifactSHA256 = strings.Repeat("0", 64) }},
				{"byte count", func(s *benchmark.ProfileSummary) { s.ArtifactBytes++ }},
				{"schema", func(s *benchmark.ProfileSummary) { s.SchemaVersion = "unknown" }},
				{"status", func(s *benchmark.ProfileSummary) { s.Status = "undersampled" }},
				{"kind", func(s *benchmark.ProfileSummary) { s.Kind = "unknown" }},
				{"period", func(s *benchmark.ProfileSummary) { s.Sampling.Period++ }},
				{"period type", func(s *benchmark.ProfileSummary) { s.Sampling.PeriodType = "wrong" }},
				{"collector", func(s *benchmark.ProfileSummary) { s.Sampling.CPUHz++ }},
				{"sample type", func(s *benchmark.ProfileSummary) { s.Metrics[0].Type = "wrong" }},
				{"sample unit", func(s *benchmark.ProfileSummary) { s.Metrics[0].Unit = "wrong" }},
				{"total", func(s *benchmark.ProfileSummary) { s.Metrics[0].Total++ }},
				{"records", func(s *benchmark.ProfileSummary) { s.Metrics[0].PositiveSamples++ }},
				{"missing metric", func(s *benchmark.ProfileSummary) { s.Metrics = s.Metrics[:1] }},
				{"flat", func(s *benchmark.ProfileSummary) { s.Metrics[0].Top[0].Flat++ }},
				{"cumulative", func(s *benchmark.ProfileSummary) { s.Metrics[0].Top[0].Cumulative++ }},
				{"omitted cost", func(s *benchmark.ProfileSummary) { s.Metrics[0].Top = s.Metrics[0].Top[:1] }},
				{"duplicate cost", func(s *benchmark.ProfileSummary) { s.Metrics[0].Top[1] = s.Metrics[0].Top[0] }},
				{"invented zero cost", func(s *benchmark.ProfileSummary) {
					s.Metrics[0].Top = []benchmark.ProfileCost{{Function: "main.invented"}}
				}},
				{"ranking", func(s *benchmark.ProfileSummary) {
					s.Metrics[0].Top[0], s.Metrics[0].Top[1] = s.Metrics[0].Top[1], s.Metrics[0].Top[0]
				}},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					// Fresh literal fixture avoids shared slices between mutations.
					_, changed := reconciliationFixture(kind)
					changed.ArtifactSHA256, changed.ArtifactBytes = summary.ArtifactSHA256, summary.ArtifactBytes
					mutation.change(&changed)
					if err := reconcileProfile(path, changed); err == nil {
						t.Fatal("altered evidence accepted")
					}
				})
			}
		})
	}
}

func TestProfileReconciliationRequiresNativeSamplingAndAdequacy(t *testing.T) {
	for _, name := range []string{"native types", "native period", "CPU sample time", "negative costs", "undersampled"} {
		t.Run(name, func(t *testing.T) {
			parsed, summary := reconciliationFixture("cpu")
			switch name {
			case "native types":
				parsed.SampleType[0].Type, summary.Metrics[0].Type = "wrong", "wrong"
			case "native period":
				parsed.Period, summary.Sampling.Period = 1, 1
			case "CPU sample time":
				parsed.Sample[0].Value[1]++
			case "negative costs":
				parsed.Sample[0].Value = []int64{-1, -10000000}
			case "undersampled":
				parsed.Sample = parsed.Sample[:1]
				parsed.Sample[0].Value = []int64{1, 10000000}
				for index, total := range []int64{1, 10000000} {
					summary.Metrics[index].Total, summary.Metrics[index].PositiveSamples = total, 1
					summary.Metrics[index].Top = []benchmark.ProfileCost{{Function: "main.leaf", Flat: total, Cumulative: total}, {Function: "main.root", Cumulative: total}}
				}
			}
			path := writeReconciliationProfile(t, parsed, &summary)
			if err := reconcileProfile(path, summary); err == nil {
				t.Fatal("invalid capture accepted as valid evidence")
			}
		})
	}
}

func TestProfileReconciliationTopTenBoundary(t *testing.T) {
	parsed, summary := reconciliationFixture("cpu")
	parsed.Sample, parsed.Function, parsed.Location = nil, nil, nil
	for index := range 11 {
		function := &profile.Function{ID: uint64(index + 1), Name: fmt.Sprintf("main.f%02d", index)}
		location := &profile.Location{ID: function.ID, Line: []profile.Line{{Function: function}}}
		parsed.Function, parsed.Location = append(parsed.Function, function), append(parsed.Location, location)
		parsed.Sample = append(parsed.Sample, &profile.Sample{Location: []*profile.Location{location}, Value: []int64{2, 20000000}})
	}
	for index, total := range []int64{22, 220000000} {
		summary.Metrics[index].Total, summary.Metrics[index].PositiveSamples, summary.Metrics[index].Top = total, 11, nil
		for function := range 10 {
			summary.Metrics[index].Top = append(summary.Metrics[index].Top, benchmark.ProfileCost{Function: fmt.Sprintf("main.f%02d", function), Flat: total / 11, Cumulative: total / 11})
		}
	}
	path := writeReconciliationProfile(t, parsed, &summary)
	if err := reconcileProfile(path, summary); err != nil {
		t.Fatalf("top ten rejected: %v", err)
	}
	summary.Metrics[0].Top[9].Function = "main.f10"
	if err := reconcileProfile(path, summary); err == nil {
		t.Fatal("incorrect tie cutoff accepted")
	}
}

func TestProfileFailureStatusKeepsOnlyKnownVocabulary(t *testing.T) {
	for _, status := range []string{"missing", "unavailable", "corrupt", "empty", "undersampled", "capture_failed", "workload_failed", "output_failed", "invalid_manifest", "artifact_mismatch", "sampling_mismatch", "unsupported", "C:/private/machine", "valid"} {
		data, err := json.Marshal(benchmark.Manifest{Profile: &benchmark.ProfileSummary{Status: status}})
		if err != nil {
			t.Fatal(err)
		}
		want := status
		if status == "C:/private/machine" || status == "valid" {
			want = "unavailable"
		}
		if got := profileFailureStatus(data); got != want {
			t.Fatalf("status %q reported as %q", status, got)
		}
	}
	if got := profileFailureStatus([]byte("C:/private/machine")); got != "unavailable" {
		t.Fatalf("invalid JSON reported as %q", got)
	}
}
