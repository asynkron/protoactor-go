// Copyright (C) 2017 Asynkron.se <http://www.asynkron.se>

package main

import (
	"errors"
	"io"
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
	var captured results
	publish := func(r results) error {
		captured = r
		return nil
	}
	if err := finishCoverageTests(report, nil, nil, publish, io.Discard); err == nil {
		t.Fatal("a comparable failure was accepted for coverage")
	}
	if captured.Counts.Passed != 1 || captured.Counts.Failed != 1 || len(captured.Failures) != 1 ||
		captured.Failures[0] != (testID{Suite: "example", Test: "TestFail"}) || len(captured.Observations) != 2 {
		t.Fatalf("lost the failing case from the instrumented run: %+v", captured)
	}
	if err := coverageResult(counts{Skipped: 1, Total: 1}, nil, nil); err == nil {
		t.Fatal("an entirely skipped run was accepted for coverage")
	}
	passing := counts{Passed: 2, Skipped: 1, Total: 3}
	unavailable := func(results) error { return errors.New("optional capture unavailable") }
	if err := finishCoverageTests(results{Counts: passing}, nil, nil, unavailable, io.Discard); err != nil {
		t.Fatalf("missing optional statistics rejected valid coverage: %v", err)
	}
	runErr, cleanupErr := errors.New("incomplete test run"), errors.New("cleanup failed")
	for _, pair := range [][2]error{{runErr, nil}, {nil, cleanupErr}, {runErr, cleanupErr}} {
		err := finishCoverageTests(results{Counts: passing}, pair[0], pair[1], func(results) error {
			t.Fatal("an incomplete run published test evidence")
			return nil
		}, io.Discard)
		if err == nil || errors.Is(err, runErr) != (pair[0] != nil) || errors.Is(err, cleanupErr) != (pair[1] != nil) {
			t.Fatalf("lost coverage errors %v: %v", pair, err)
		}
	}
	if err := coverageResult(passing, nil, nil); err != nil {
		t.Fatal(err)
	}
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
