// Copyright (C) 2017 Asynkron.se <http://www.asynkron.se>

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func coveragePath(capture string) string {
	dir := "coverage"
	if capture != "" {
		dir = filepath.Join(capture, "coverage-native")
	}
	return filepath.Join(dir, "go-coverprofile.out")
}

func runCoverage(capture string) error {
	target, err := filepath.Abs(coveragePath(capture))
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Go writes a partial profile even when tests fail. Keep it private until
	// the entire root suite and service cleanup have both succeeded.
	stage, err := os.MkdirTemp(dir, ".profile-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	profile := filepath.Join(stage, filepath.Base(target))
	environment, cleanup, err := startServices()
	if err != nil {
		return err
	}
	var report results
	testErr := report.runModule(".", environment, profile)
	var publish func(results) error
	if capture != "" {
		publish = func(r results) error { return writeEvidence(capture, r, nil) }
	}
	if err := finishCoverageTests(report, testErr, cleanup(), publish, os.Stderr); err != nil {
		return err
	}
	if err := os.Rename(profile, target); err != nil {
		fmt.Fprintln(os.Stderr, "coverage: failure-phase=go_report")
		return err
	}
	fmt.Printf("Go coverage: %d passed, %d skipped, profile %s\n", report.Counts.Passed, report.Counts.Skipped, target)
	return nil
}

// A complete test stream can identify failing cases even when the profile
// must be discarded. Optional statistics never determine the command verdict.
func finishCoverageTests(report results, testErr, cleanupErr error, publish func(results) error, diagnostics io.Writer) error {
	if publish != nil && report.Counts.Total > 0 && testErr == nil && cleanupErr == nil {
		if err := publish(report); err != nil {
			fmt.Fprintln(diagnostics, "coverage: optional test evidence unavailable")
		}
	}
	if testErr != nil || report.Counts.Failed > 0 || report.Counts.Passed == 0 {
		fmt.Fprintln(diagnostics, "coverage: failure-phase=root_go_tests")
	}
	return coverageResult(report.Counts, testErr, cleanupErr)
}

func coverageResult(c counts, testErr, cleanupErr error) error {
	// Ordinary quality can retain comparable test failures. Coverage cannot
	// publish measurements from a failing suite, even with a complete stream.
	if err := errors.Join(testErr, cleanupErr); err != nil {
		return err
	}
	if c.Failed != 0 || c.Passed == 0 {
		return fmt.Errorf("coverage requires successful tests: %d passed, %d failed, %d skipped", c.Passed, c.Failed, c.Skipped)
	}
	return nil
}
