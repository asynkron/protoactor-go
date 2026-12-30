// Copyright (C) 2017 Asynkron.se <http://www.asynkron.se>

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoverageNeedsPassingTestsAndCleanShutdown(t *testing.T) {
	stream := strings.NewReader(`
		{"Action":"start","Package":"example"}
		{"Action":"run","Package":"example","Test":"TestPass"}
		{"Action":"pass","Package":"example","Test":"TestPass"}
		{"Action":"run","Package":"example","Test":"TestFail"}
		{"Action":"fail","Package":"example","Test":"TestFail"}
		{"Action":"fail","Package":"example"}`)
	var report results
	if err := report.collect(stream, io.Discard); err != nil {
		t.Fatal(err)
	}
	capture := t.TempDir()
	if err := finishCoverageTests(report, nil, nil, capture, io.Discard); err == nil {
		t.Fatal("a comparable failure was accepted for coverage")
	}
	evidence := readCoverageEvidence(t, capture)
	if evidence.Status != "complete" || evidence.Payload == nil || evidence.Reason != "" {
		t.Fatalf("complete failing stream lost its statistics: %+v", evidence)
	}
	captured := evidence.Payload
	if captured.Counts.Passed != 1 || captured.Counts.Failed != 1 || len(captured.Failures) != 1 ||
		captured.Failures[0] != (testID{Suite: "example", Test: "TestFail"}) || len(captured.Observations) != 2 {
		t.Fatalf("lost the failing case from the instrumented run: %+v", captured)
	}
	if err := finishCoverageTests(results{Counts: counts{Skipped: 1, Total: 1}}, nil, nil, capture, io.Discard); err == nil {
		t.Fatal("an entirely skipped run was accepted for coverage")
	}
	if evidence := readCoverageEvidence(t, capture); evidence.Status != "complete" || evidence.Payload == nil || evidence.Payload.Counts.Skipped != 1 {
		t.Fatalf("complete skipped stream lost its statistics: %+v", evidence)
	}
	passing := counts{Passed: 2, Skipped: 1, Total: 3}
	if err := finishCoverageTests(results{Counts: passing}, nil, nil, capture, io.Discard); err != nil {
		t.Fatal(err)
	}
	if evidence := readCoverageEvidence(t, capture); evidence.Status != "complete" || evidence.Payload == nil || evidence.Payload.Counts != passing {
		t.Fatalf("passing stream lost its statistics: %+v", evidence)
	}
}

func TestCoverageRetainsIncompleteRunAndCleanupFailures(t *testing.T) {
	var report results
	runErr := report.collect(strings.NewReader(
		`{"Action":"start","Package":"example"}
		{"Action":"run","Package":"example","Test":"TestPass"}
		{"Action":"pass","Package":"example","Test":"TestPass"}
		{"Action":"start","Package":"unfinished"}`), io.Discard)
	if runErr == nil || report.Counts.Passed != 1 {
		t.Fatalf("expected partial statistics and an incomplete stream: %+v, %v", report, runErr)
	}
	cleanupErr := errors.New("owned service cleanup failed")
	for _, test := range []struct {
		name                string
		testErr, cleanupErr error
	}{
		{"incomplete stream", runErr, nil},
		{"cleanup", nil, cleanupErr},
		{"both", runErr, cleanupErr},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := t.TempDir()
			var diagnostics strings.Builder
			err := finishCoverageTests(report, test.testErr, test.cleanupErr, capture, &diagnostics)
			if err == nil || errors.Is(err, runErr) != (test.testErr != nil) || errors.Is(err, cleanupErr) != (test.cleanupErr != nil) {
				t.Fatalf("lost coverage errors: %v", err)
			}
			evidence := readCoverageEvidence(t, capture)
			if evidence.Status != "translation_failed" || evidence.Reason != err.Error() || evidence.Payload != nil {
				t.Fatalf("failure published complete or unhelpful evidence: %+v", evidence)
			}
			if !strings.Contains(diagnostics.String(), err.Error()) {
				t.Fatalf("missing operational diagnostic: %s", &diagnostics)
			}
		})
	}
}

func TestCoverageRetainsPrerequisiteFailure(t *testing.T) {
	capture := t.TempDir()
	// Block profile setup before any service is started, leaving capture writable.
	if err := os.WriteFile(filepath.Dir(coveragePath(capture)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := runCoverage(capture)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("lost profile setup error: %v", err)
	}
	evidence := readCoverageEvidence(t, capture)
	if evidence.Status != "translation_failed" || evidence.Reason != err.Error() || evidence.Payload != nil {
		t.Fatalf("prerequisite failure lost its reason: %+v", evidence)
	}
}

func TestCoverageEvidenceIsBestEffort(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "capture")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	problem := errors.New("go test process interrupted")
	passing := results{Counts: counts{Passed: 1, Total: 1}}
	for _, capture := range []string{"", blocked} {
		var diagnostics strings.Builder
		err := finishCoverageTests(passing, problem, nil, capture, &diagnostics)
		if !errors.Is(err, problem) || !strings.Contains(diagnostics.String(), problem.Error()) {
			t.Fatalf("lost original error or diagnostic: %v, %s", err, &diagnostics)
		}
		if capture != "" && !strings.Contains(diagnostics.String(), "failure evidence unavailable:") {
			t.Fatalf("missing evidence-write diagnostic: %s", &diagnostics)
		}
		diagnostics.Reset()
		if err := finishCoverageTests(passing, nil, nil, capture, &diagnostics); err != nil {
			t.Fatalf("missing optional statistics rejected valid coverage: %v", err)
		}
		if capture != "" && !strings.Contains(diagnostics.String(), "optional test evidence unavailable:") {
			t.Fatalf("missing optional evidence diagnostic: %s", &diagnostics)
		}
	}
}

type coverageTestEvidence struct {
	Status  string
	Reason  string
	Payload *results
}

func readCoverageEvidence(t *testing.T, capture string) coverageTestEvidence {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(capture, "go-tests.quality-evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var evidence coverageTestEvidence
	if err := json.Unmarshal(data, &evidence); err != nil {
		t.Fatal(err)
	}
	return evidence
}

func TestCoverageSeparatesWorkerCaptureFromLocalReport(t *testing.T) {
	capture := filepath.Join("worker output", "attempt 2")
	if got := coveragePath(capture); got != filepath.Join(capture, "coverage-native", "go-coverprofile.out") {
		t.Fatalf("worker profile escaped the capture directory: %s", got)
	}
	if got := coveragePath(""); got != filepath.Join("coverage", "go-coverprofile.out") {
		t.Fatalf("unexpected local profile: %s", got)
	}
}
