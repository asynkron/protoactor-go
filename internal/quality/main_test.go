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
