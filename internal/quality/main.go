// Command quality runs the repository checks or a separate root-module coverage pass.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type counts struct {
	Total   int `json:"total"`
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

type testID struct {
	Suite string `json:"suite"`
	Test  string `json:"test"`
}

type observation struct {
	testID
	Status        string `json:"status"`
	DurationNanos int64  `json:"duration_nanos"`
}

type results struct {
	Counts       counts        `json:"counts"`
	Failures     []testID      `json:"failures,omitempty"`
	Observations []observation `json:"observations"`
	diagnostics  failureOutput
}

type failureOutput struct {
	text    bytes.Buffer
	omitted int
}

func (o *failureOutput) write(text string, limit int) {
	o.text.WriteString(text)
	if excess := o.text.Len() - limit; excess > 0 {
		o.text.Next(excess)
		o.omitted += excess
	}
}

// Write retains a bounded tail of failure diagnostics for final error reporting.
func (o *failureOutput) Write(data []byte) (int, error) {
	o.write(string(data), 16*1024)
	return len(data), nil
}

func (o *failureOutput) log(log io.Writer, id testID) {
	// A single record keeps assertion and race details out of verbose package
	// output bursts, which can exhaust the native log sink's line budget.
	data, _ := json.Marshal(struct {
		Output       string `json:"output"`
		OmittedBytes int    `json:"omitted_bytes"`
	}{o.text.String(), o.omitted})
	fmt.Fprintf(log, "FAIL %s %s %s\n", id.Suite, id.Test, data)
}

func main() {
	coverage := flag.Bool("coverage", false, "measure root-module test coverage")
	lintOnly := flag.Bool("lint", false, "run only the repository revive lint check")
	flag.BoolVar(lintOnly, "lint-only", false, "run repository lint without tests or services")
	flag.Parse()
	if flag.NArg() != 0 || (*coverage && *lintOnly) {
		flag.Usage()
		os.Exit(2)
	}
	if *coverage {
		if err := runCoverage(os.Getenv("FAKTORIAL_COVERAGE_OUTPUT_DIR")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *lintOnly {
		if lintErr := runLint(); lintErr != nil {
			fmt.Fprintln(os.Stderr, lintErr)
			os.Exit(1)
		}
		return
	}
	// Lint reads source and needs no test services. Overlap its cold tool build
	// and scan with generation and tests, then join before smoke/profile work.
	lintDone := make(chan error, 1)
	go func() { lintDone <- runLint() }()

	var report results
	// Run tests even when lint fails, but never publish complete acceptance
	// evidence when a required lint or service prerequisite failed.
	// Regenerate in isolation before consumer tests. A stale committed artifact
	// or unavailable compiler cannot produce complete acceptance evidence.
	err := runCommand("go", "run", "./internal/grainregen", "-check")
	environment, cleanup, testErr := startServices()
	if testErr == nil {
		testErr = report.run(environment, lintDone)
		err = errors.Join(err, cleanup())
	} else {
		// Even a service-start failure must join the owned lint process and
		// retain its result before evidence is written or the command exits.
		testErr = errors.Join(testErr, <-lintDone)
	}
	err = errors.Join(err, testErr)
	if dir := os.Getenv("FAKTORIAL_QUALITY_EVIDENCE_DIR"); dir != "" {
		err = errors.Join(err, writeEvidence(dir, report, err))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	c := report.Counts
	fmt.Printf("Go tests: %d passed, %d failed, %d skipped\n", c.Passed, c.Failed, c.Skipped)
	if c.Failed > 0 {
		os.Exit(1)
	}
}

func (r *results) run(environment []string, lintDone <-chan error) error {
	// Nested modules are not included by the root ./... pattern. Keep the
	// audited benchmark harnesses in the same native gate. The bounded CLI
	// smoke presets run separately below; legacy main programs stay opt-in.
	var problems []error
	// The direct peer uses allocated loopback ports and no cluster services.
	// Overlap its independent setup/execution with Go acceptance, but keep its
	// report private until the join so counters and observations have one writer.
	var interopReport results
	interopDone := make(chan error, 1)
	go func() { interopDone <- interopReport.runDotNetRemoting(environment) }()
	// Peer fixtures use private source/output directories, an in-memory provider
	// and dynamically allocated loopback ports. Their cold fetch/restore/build
	// can overlap Go suites; join before profiles so captures stay isolated.
	var dotNetReport results
	dotNetDone := make(chan error, 1)
	go func() { dotNetDone <- dotNetReport.runDotNet(environment) }()
	// Keep race acceptance at mailbox, actor, extensions, tracing middleware, event probe, and scheduler
	// ownership boundaries. Separate counts avoid duplicate test identities.
	var raceReport results
	if err := raceReport.runGoTest(environment, []string{"test", "-mod=readonly", "-json", "-vet=all", "-race", "-count=1", "-timeout=2m", "./actor", "./extensions", "./actor/middleware/opentelemetry", "./actor/middleware/protozip", "./testkit", "./eventstream", "./scheduler", "./examples/benchmark"}); err != nil {
		problems = append(problems, fmt.Errorf("race tests: %w", err))
	}
	if raceReport.Counts.Failed > 0 {
		problems = append(problems, fmt.Errorf("race tests: %d failed", raceReport.Counts.Failed))
	}
	// Execute the supervision regressions as a 32-bit binary. Compilation alone
	// cannot prove that positive retry delays survive architecture narrowing.
	// Keep phase counts separate from root-module test identities.
	var backoffReport results
	backoffEnvironment := append(append([]string{}, environment...), "GOARCH=386", "CGO_ENABLED=0")
	if err := backoffReport.runGoTest(backoffEnvironment, []string{"test", "-mod=readonly", "-json", "-vet=all", "-count=1", "-timeout=2m", "-run=^TestExponentialBackoffStrategy_", "./actor"}); err != nil {
		problems = append(problems, fmt.Errorf("actor supervision 386 tests: %w", err))
	}
	if backoffReport.Counts.Failed > 0 || backoffReport.Counts.Skipped > 0 {
		problems = append(problems, fmt.Errorf("actor supervision 386 tests: %d failed, %d skipped", backoffReport.Counts.Failed, backoffReport.Counts.Skipped))
	}
	for _, module := range []string{".", "examples/actor-inprocess-benchmark", "examples/actor-spawn-benchmark", "examples/remote-benchmark"} {
		if err := r.runModule(module, environment, ""); err != nil {
			problems = append(problems, fmt.Errorf("module %s: %w", module, err))
		}
	}
	if err := <-interopDone; err != nil {
		problems = append(problems, fmt.Errorf("Go/.NET remoting: %w", err))
	}
	r.Counts.Total += interopReport.Counts.Total
	r.Counts.Passed += interopReport.Counts.Passed
	r.Counts.Failed += interopReport.Counts.Failed
	r.Counts.Skipped += interopReport.Counts.Skipped
	r.Failures = append(r.Failures, interopReport.Failures...)
	r.Observations = append(r.Observations, interopReport.Observations...)
	if err := <-dotNetDone; err != nil {
		problems = append(problems, fmt.Errorf("mixed-runtime cluster acceptance: %w", err))
	}
	r.Counts.Total += dotNetReport.Counts.Total
	r.Counts.Passed += dotNetReport.Counts.Passed
	r.Counts.Failed += dotNetReport.Counts.Failed
	r.Counts.Skipped += dotNetReport.Counts.Skipped
	r.Failures = append(r.Failures, dotNetReport.Failures...)
	r.Observations = append(r.Observations, dotNetReport.Observations...)
	if err := <-lintDone; err != nil {
		problems = append(problems, fmt.Errorf("lint: %w", err))
	}
	if err := runBaselines(environment); err != nil {
		problems = append(problems, fmt.Errorf("actor baseline smokes: %w", err))
	}
	// Keep phase results after verbose benchmark output so retained log tails
	// include the race outcome and the identities of skipped tests.
	fmt.Printf("Race tests: %d passed, %d failed, %d skipped\n", raceReport.Counts.Passed, raceReport.Counts.Failed, raceReport.Counts.Skipped)
	fmt.Printf("Actor supervision GOARCH=386 CGO_ENABLED=0 tests: %d passed, %d failed, %d skipped\n", backoffReport.Counts.Passed, backoffReport.Counts.Failed, backoffReport.Counts.Skipped)
	for _, result := range backoffReport.Observations {
		if result.Status == "skipped" {
			fmt.Printf("Skipped 386 test: %s %s\n", result.Suite, result.Test)
		}
	}
	for _, report := range []*results{&raceReport, r} {
		for _, result := range report.Observations {
			if result.Status == "skipped" {
				fmt.Printf("Skipped test: %s %s\n", result.Suite, result.Test)
			}
		}
	}
	return errors.Join(problems...)
}

func (r *results) runModule(module string, environment []string, profile string) error {
	args := []string{"-C", module, "test", "-mod=readonly", "-json", "-vet=all"}
	if module == "." {
		// Packages share fixed integration-test ports, so run them serially.
		// Disable caching so each run exercises its own service instances.
		args = append(args, "-count=1", "-p=1", "-timeout=10m")
		if profile != "" {
			args = append(args, "-covermode=atomic", "-coverprofile="+profile)
		}
	} else {
		args = append(args, "-short", "-timeout=60s")
	}
	return r.runGoTest(environment, append(args, "./..."))
}

func (r *results) runGoTest(environment []string, args []string) error {
	// Retain the active phase even when the native deadline interrupts a quiet
	// test stream before a final report can be written.
	started := time.Now()
	before := r.Counts
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), environment...)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	// Keep command boundaries visible when the native deadline interrupts a
	// quiet test stream before the final phase summaries can be printed.
	fmt.Printf("Go test starting: %q\n", args)
	if err := cmd.Start(); err != nil {
		return err
	}
	err = r.collect(stdout, os.Stdout)
	stdout.Close()
	waitErr := cmd.Wait()
	fmt.Printf("Go test finished: %q duration=%s process_error=%v collection_error=%v tests=%d passed=%d failed=%d skipped=%d\n",
		args, time.Since(started), waitErr, err, r.Counts.Total-before.Total, r.Counts.Passed-before.Passed, r.Counts.Failed-before.Failed, r.Counts.Skipped-before.Skipped)
	if err != nil {
		return err
	}
	failures := r.Counts.Failed - before.Failed
	if failures == 0 {
		return waitErr
	}
	// Only a normal test failure can supply comparable baseline evidence.
	if exit, ok := waitErr.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		return fmt.Errorf("unexpected go test exit with %d failures: %v", failures, waitErr)
	}
	return nil
}

// Package events delimit the stream but never count as tests. A build or
// package failure without a failed test cannot be compared to a test baseline.
func (r *results) collect(input io.Reader, log io.Writer) error {
	log = io.MultiWriter(log, &r.diagnostics)
	before := r.Counts.Total
	decoder := json.NewDecoder(input)
	type packageRun struct {
		running map[string]*failureOutput
		failed  bool
		output  failureOutput
	}
	packages := make(map[string]*packageRun)
	var problem error
	for {
		var event struct {
			Action, Package, Test, Output string
			Elapsed                       float64
		}
		err := decoder.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("decode go test output: %w", err)
		}
		id := testID{event.Package, event.Test}
		pkg := packages[id.Suite]
		switch event.Action {
		case "build-output":
			fmt.Fprint(log, event.Output)
		case "build-fail":
			problem = errors.New("go test reported a build failure")
		case "start":
			if pkg != nil || id.Suite == "" || id.Test != "" {
				return fmt.Errorf("unexpected package start for %v", id)
			}
			packages[id.Suite] = &packageRun{running: make(map[string]*failureOutput)}
		case "output":
			if pkg != nil {
				if output := pkg.running[id.Test]; id.Test != "" && output != nil {
					output.write(event.Output, 16*1024)
				} else {
					// Retain unattributed diagnostics for package-only failures.
					pkg.output.write(event.Output, 64*1024)
				}
			}
		case "run":
			if pkg == nil || id.Test == "" || pkg.running[id.Test] != nil {
				return fmt.Errorf("unexpected test start for %v", id)
			}
			pkg.running[id.Test] = &failureOutput{}
		case "pass", "fail", "skip":
			if pkg == nil || id.Test != "" && pkg.running[id.Test] == nil {
				return fmt.Errorf("unexpected %s for %v", event.Action, id)
			}
			if id.Test == "" {
				if event.Action == "fail" {
					if pkg.output.text.Len() > 0 {
						pkg.output.log(log, id)
					}
					// A panic can end a package before its active tests report
					// their terminal events. Preserve those diagnostics as well.
					for name, output := range pkg.running {
						output.log(log, testID{Suite: id.Suite, Test: name})
					}
				}
				if len(pkg.running) != 0 || (event.Action == "fail") != pkg.failed {
					problem = fmt.Errorf("incomplete test results for package %s", id.Suite)
				}
				delete(packages, id.Suite)
				continue
			}
			r.record(id, event.Action, event.Elapsed)
			if event.Action == "fail" {
				pkg.failed = true
				pkg.running[id.Test].log(log, id)
			}
			delete(pkg.running, id.Test)
		}
	}
	if problem != nil {
		return problem
	}
	if len(packages) != 0 || r.Counts.Total == before {
		return errors.New("go test produced incomplete or empty results")
	}
	return nil
}

func (r *results) record(id testID, action string, elapsed float64) {
	item := observation{testID: id, DurationNanos: int64(elapsed * float64(time.Second))}
	r.Counts.Total++
	switch action {
	case "pass":
		item.Status = "passed"
		r.Counts.Passed++
	case "skip":
		item.Status = "skipped"
		r.Counts.Skipped++
	case "fail":
		item.Status = "failed"
		r.Counts.Failed++
		r.Failures = append(r.Failures, id)
	}
	r.Observations = append(r.Observations, item)
}

func writeEvidence(dir string, report results, problem error) error {
	envelope := map[string]any{
		"schema_version": "quality-evidence.v1",
		"producer_id":    "go-tests",
		"kind":           "test-results",
		"payload_schema": "test-results.v1",
	}
	if problem == nil {
		envelope["status"] = "complete"
		envelope["payload"] = report
	} else {
		envelope["status"] = "translation_failed"
		envelope["reason"] = problem.Error()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".go-tests-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(envelope)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "go-tests.quality-evidence.json"))
}
