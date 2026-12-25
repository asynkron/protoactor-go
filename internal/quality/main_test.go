package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrerequisiteFailureCannotPublishCompleteEvidence(t *testing.T) {
	const failure = "required prerequisite failed"
	dir := t.TempDir()
	report := results{Counts: counts{Total: 1, Passed: 1}}
	if err := writeEvidence(dir, report, errors.New(failure)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "go-tests.quality-evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope["status"] != "translation_failed" || envelope["reason"] != failure || envelope["payload"] != nil {
		t.Fatalf("prerequisite failure published acceptance evidence: %s", data)
	}
}

func TestInterleavedPackages(t *testing.T) {
	stream := strings.NewReader(`
		{"Action":"start","Package":"a"}
		{"Action":"start","Package":"b"}
		{"Action":"run","Package":"a","Test":"TestSend"}
		{"Action":"run","Package":"b","Test":"TestSend"}
		{"Action":"run","Package":"a","Test":"TestSend/slow"}
		{"Action":"skip","Package":"a","Test":"TestSend/slow"}
		{"Action":"fail","Package":"b","Test":"TestSend","Elapsed":0.125}
		{"Action":"fail","Package":"b"}
		{"Action":"pass","Package":"a","Test":"TestSend"}
		{"Action":"pass","Package":"a"}
		{"Action":"start","Package":"empty"}
		{"Action":"skip","Package":"empty"}`)
	var report results
	if err := report.collect(stream, io.Discard); err != nil {
		t.Fatal(err)
	}
	if report.Counts != (counts{Total: 3, Passed: 1, Failed: 1, Skipped: 1}) {
		t.Fatalf("unexpected counts: %+v", report.Counts)
	}
	id := testID{Suite: "b", Test: "TestSend"}
	if len(report.Failures) != 1 || report.Failures[0] != id {
		t.Fatalf("unexpected failures: %+v", report.Failures)
	}
	if len(report.Observations) != 3 || report.Observations[1] != (observation{id, "failed", int64(125 * time.Millisecond)}) {
		t.Fatalf("unexpected observations: %+v", report.Observations)
	}
}

func TestIncompleteResultsCannotMatchBaseline(t *testing.T) {
	// A genuine test failure must not mask a second, unrelated command failure.
	const failure = `
		{"Action":"start","Package":"a"}
		{"Action":"run","Package":"a","Test":"TestSend"}
		{"Action":"fail","Package":"a","Test":"TestSend"}
		{"Action":"fail","Package":"a"}`
	for name, stream := range map[string]string{
		"empty":        "",
		"truncated":    failure + `{"Action":"start","Package":"b"}`,
		"garbled":      failure + `{"Action":`,
		"build error":  failure + `{"Action":"build-fail","ImportPath":"b"}`,
		"package only": failure + `{"Action":"start","Package":"b"}{"Action":"fail","Package":"b"}`,
		"orphan test":  failure + `{"Action":"run","Package":"b","Test":"X"}{"Action":"pass","Package":"b","Test":"X"}`,
		"missing end":  failure + `{"Action":"start","Package":"b"}{"Action":"run","Package":"b","Test":"X"}{"Action":"pass","Package":"b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var report results
			if err := report.collect(strings.NewReader(stream), io.Discard); err == nil {
				t.Fatalf("accepted partial result: %+v", report)
			}
		})
	}
}

func TestLaterModuleCannotHideEmptyResults(t *testing.T) {
	var report results
	const complete = `{"Action":"start","Package":"root"}
		{"Action":"run","Package":"root","Test":"TestSend"}
		{"Action":"pass","Package":"root","Test":"TestSend"}
		{"Action":"pass","Package":"root"}`
	if err := report.collect(strings.NewReader(complete), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := report.collect(strings.NewReader(`{"Action":"start","Package":"nested"}{"Action":"skip","Package":"nested"}`), io.Discard); err == nil {
		t.Fatal("earlier tests masked an empty nested-module result")
	}
}

func TestFailureDiagnosticsSurviveLaterSuccessfulOutput(t *testing.T) {
	const failure = "WARNING: DATA RACE\nRead at 0x1234 by goroutine 9:\n    timer_test.go:99\n"
	diagnostic, err := json.Marshal(failure)
	if err != nil {
		t.Fatal(err)
	}
	const start = `{"Action":"start","Package":"example"}
		{"Action":"run","Package":"example","Test":"TestFail"}`
	failed := `{"Action":"output","Package":"example","Test":"TestFail","Output":` + string(diagnostic) + `}
		{"Action":"fail","Package":"example","Test":"TestFail"}
		{"Action":"run","Package":"example","Test":"TestPass"}`
	noise := `{"Action":"output","Package":"example","Test":"TestPass","Output":"unrelated successful test output that must not evict the earlier failure\n"}`
	const end = `{"Action":"pass","Package":"example","Test":"TestPass"}
		{"Action":"fail","Package":"example"}`
	var report results
	var log strings.Builder
	if err := report.collect(strings.NewReader(start+failed+strings.Repeat(noise, 2048)+end), &log); err != nil {
		t.Fatal(err)
	}
	if report.Counts != (counts{Total: 2, Passed: 1, Failed: 1}) {
		t.Fatalf("unexpected counts: %+v", report.Counts)
	}
	if strings.Count(log.String(), "\n") != 1 || strings.Contains(log.String(), "unrelated successful") {
		t.Fatal("failure diagnostics were flooded by successful test output")
	}
	var got struct {
		Output       string `json:"output"`
		OmittedBytes int    `json:"omitted_bytes"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(log.String(), "FAIL example TestFail ")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Output != failure || got.OmittedBytes != 0 {
		t.Fatalf("lost failure diagnostic: %+v", got)
	}
	var retained struct {
		Output string `json:"output"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(report.diagnostics.text.String(), "FAIL example TestFail ")), &retained); err != nil {
		t.Fatal(err)
	}
	if retained.Output != failure || report.diagnostics.omitted != 0 {
		t.Fatal("final-error diagnostics lost the failure after later successful output")
	}
}

func TestFailureDiagnosticsReportTruncation(t *testing.T) {
	output := strings.Repeat("verbose test output\n", 2048) + "final assertion failure\n"
	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	stream := `{"Action":"start","Package":"example"}
		{"Action":"run","Package":"example","Test":"TestFail"}
		{"Action":"output","Package":"example","Test":"TestFail","Output":` + string(encoded) + `}
		{"Action":"fail","Package":"example","Test":"TestFail"}
		{"Action":"fail","Package":"example"}`
	var report results
	var log strings.Builder
	if err := report.collect(strings.NewReader(stream), &log); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Output       string `json:"output"`
		OmittedBytes int    `json:"omitted_bytes"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(log.String(), "FAIL example TestFail ")), &got); err != nil {
		t.Fatal(err)
	}
	if got.OmittedBytes <= 0 || got.OmittedBytes > len(output) || got.Output != output[got.OmittedBytes:] || len(got.Output) > 16*1024 {
		t.Fatalf("incorrect bounded diagnostic: retained=%d omitted=%d", len(got.Output), got.OmittedBytes)
	}
	if report.diagnostics.text.Len() > 16*1024 || report.diagnostics.omitted == 0 || !strings.Contains(report.diagnostics.text.String(), "final assertion failure") {
		t.Fatal("final-error diagnostics must remain bounded and retain the assertion tail")
	}
}

func TestAbruptPackageFailureRetainsActiveTestDiagnostics(t *testing.T) {
	const stream = `{"Action":"start","Package":"example"}
		{"Action":"run","Package":"example","Test":"TestPanic"}
		{"Action":"output","Package":"example","Test":"TestPanic","Output":"callback panic details\n"}
		{"Action":"output","Package":"example","Output":"package failure details\n"}
		{"Action":"fail","Package":"example"}`
	var report results
	var log strings.Builder
	if err := report.collect(strings.NewReader(stream), &log); err == nil {
		t.Fatal("accepted a package failure without terminal test results")
	}
	if !strings.Contains(log.String(), "callback panic details") || !strings.Contains(log.String(), "package failure details") {
		t.Fatalf("lost abrupt failure diagnostics: %s", log.String())
	}
}
