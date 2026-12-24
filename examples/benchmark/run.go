package benchmark

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// Sample records one iteration, with setup and joined teardown outside the
// measured UTC interval. A failed sample may contain only acknowledged work.
type Sample struct {
	Index      int       `json:"index"`
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at"`
	ElapsedNS  int64     `json:"elapsed_ns"`
	SetupNS    int64     `json:"setup_ns"`
	TeardownNS int64     `json:"teardown_ns"`
	Completed  Work      `json:"completed"`
	Status     string    `json:"status"`
}

// Manifest is the shared v1 contract. Instrumented timings are never baselines.
type Manifest struct {
	SchemaVersion string            `json:"schema_version"`
	RunID         string            `json:"run_id"`
	Mode          string            `json:"mode"`
	Config        Config            `json:"parameters"`
	Environment   Environment       `json:"environment"`
	StartedAt     time.Time         `json:"started_at"`
	EndedAt       time.Time         `json:"ended_at"`
	Completed     Work              `json:"completed"`
	ElapsedNS     int64             `json:"elapsed_ns"`
	Unit          string            `json:"unit"`
	Status        string            `json:"status"`
	Error         string            `json:"error,omitempty"`
	Warmup        []Sample          `json:"warmup"`
	Samples       []Sample          `json:"samples"`
	Telemetry     *TelemetrySummary `json:"telemetry,omitempty"`
}

// Iteration runs one bounded workload, including joined cleanup before return.
type Iteration func(context.Context, Config) (Sample, error)

// Run executes warm-up and measured iterations under a whole-run deadline.
// Work counts, not timings, decide completeness. Failures never become success.
func Run(parent context.Context, c Config, environment Environment, iteration Iteration) (Manifest, error) {
	return run(parent, c, environment, iteration, nil, nil)
}

// RunInstrumented executes the same workload with opt-in bounded telemetry.
// It temporarily owns the global OTel provider; callers must not run unrelated
// instrumented actor systems concurrently in the same process.
func RunInstrumented(parent context.Context, c Config, environment Environment, iteration Iteration, options TelemetryOptions) (Manifest, error) {
	if err := options.validate(); err != nil {
		return Manifest{}, err
	}
	return run(parent, c, environment, iteration, &options, nil)
}

func run(parent context.Context, c Config, environment Environment, iteration Iteration, options *TelemetryOptions, verifySource func() error) (Manifest, error) {
	want, err := c.Expected()
	if err != nil {
		return Manifest{}, err
	}
	if options != nil {
		if !validHex(environment.GitSHA, 20) && !validHex(environment.GitSHA, 32) {
			return Manifest{}, errors.New("instrumented run requires a measured revision")
		}
		telemetryOwner.Lock()
		defer telemetryOwner.Unlock()
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Manifest{}, err
	}
	previous := runtime.GOMAXPROCS(c.GOMAXPROCS)
	defer runtime.GOMAXPROCS(previous)
	environment.GOMAXPROCS = runtime.GOMAXPROCS(0)
	m := Manifest{SchemaVersion: "protoactor.workload-run.v1", RunID: hex.EncodeToString(id[:]), Mode: "baseline", Config: c, Environment: environment, StartedAt: time.Now().UTC(), Status: "failed", Unit: "actors", Warmup: []Sample{}, Samples: []Sample{}}
	var telemetry *telemetryRun
	if options != nil {
		m.Mode = "instrumented"
		telemetry = startTelemetry(m, *options)
		defer telemetry.restore()
	}
	if c.Workload == "ping" {
		m.Unit = "round_trips"
	}
	ctx, cancel := context.WithTimeout(parent, c.Timeout)
	defer cancel()
	for index := 0; index < c.Warmup+c.Repeats; index++ {
		if err = ctx.Err(); err != nil {
			break
		}
		iterationCtx := ctx
		endIteration := func() {}
		if telemetry != nil && index >= c.Warmup {
			iterationCtx, endIteration = telemetry.iteration(ctx, index-c.Warmup)
		}
		sample, runErr := iteration(iterationCtx, c)
		endIteration()
		sample.Index = index
		err = errors.Join(runErr, ctx.Err())
		// A completed short iteration can fall within one clock tick. Preserve
		// that zero measurement; exact work, not clock resolution, proves completion.
		if err == nil && (sample.Completed != want || sample.ElapsedNS < 0 || sample.StartedAt.IsZero() || sample.EndedAt.Before(sample.StartedAt) || sample.SetupNS < 0 || sample.TeardownNS < 0) {
			err = errors.New("incomplete or invalid workload result")
		}
		sample.Status = "failed"
		if err == nil {
			sample.Status = "success"
		}
		if index < c.Warmup {
			m.Warmup = append(m.Warmup, sample)
		} else {
			m.Samples = append(m.Samples, sample)
			m.Completed.Add(sample.Completed)
			m.ElapsedNS += sample.ElapsedNS
		}
		if err != nil {
			break
		}
	}
	m.EndedAt = time.Now().UTC()
	if verifySource != nil {
		err = errors.Join(err, verifySource())
	}
	if telemetry != nil {
		m.Telemetry, err = telemetry.finish(m, err)
	}
	if err == nil {
		m.Status = "success"
	} else {
		m.Error = err.Error()
	}
	return m, err
}

// StopAll initiates every stop before joining any future. All actor-owned
// descendants must stop too; the library's ten-second futures bound cleanup.
func StopAll(system *actor.ActorSystem, pids []*actor.PID) error {
	futures := make([]actor.Future, 0, len(pids))
	for _, pid := range pids {
		futures = append(futures, system.Root.StopFuture(pid))
	}
	var err error
	for _, future := range futures {
		err = errors.Join(err, future.Wait())
	}
	return err
}

// Ready acknowledges Started after actor initialization and middleware.
func Ready(ready chan<- struct{}) actor.PropsOption {
	return actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
		return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
			next(ctx, envelope)
			if _, ok := envelope.Message.(*actor.Started); ok {
				ready <- struct{}{}
			}
		}
	})
}

// Execute resolves CLI options, attests the local checkout, and emits a
// manifest even when a valid workload fails. Configuration/identity failures
// return before workload allocation. The optional file is never overwritten.
func (o *Options) Execute(ctx context.Context, workload string, iteration Iteration, stdout io.Writer) error {
	c, err := o.Resolve(workload)
	if err != nil {
		return err
	}
	environment, root, err := LocalEnvironment(ctx)
	if err != nil {
		return err
	}
	var file *os.File
	if o.output != "" {
		parent, pathErr := filepath.EvalSymlinks(filepath.Dir(o.output))
		if pathErr != nil {
			return pathErr
		}
		path, pathErr := filepath.Abs(filepath.Join(parent, filepath.Base(o.output)))
		if pathErr != nil {
			return pathErr
		}
		relative, pathErr := filepath.Rel(root, path)
		// Different Windows volumes are necessarily outside this checkout.
		if pathErr != nil && strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(path)) {
			return pathErr
		}
		if pathErr == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return errors.New("output must be outside the measured checkout")
		}
		file, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
	}
	var m Manifest
	var runErr error
	if o.instrumented {
		m, runErr = run(ctx, c, environment, iteration, &o.telemetry, func() error {
			checkCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return checkCheckout(checkCtx, root, environment.GitSHA)
		})
	} else {
		m, runErr = Run(ctx, c, environment, iteration)
	}
	// Recheck source identity after the run. Never label changing source as a
	// clean measurement, even when all actors completed their work.
	if checkErr := checkCheckout(ctx, root, environment.GitSHA); checkErr != nil {
		runErr = errors.Join(runErr, checkErr)
		m.Status, m.Error = "failed", runErr.Error()
	}
	writeErr := json.NewEncoder(stdout).Encode(m)
	if file != nil {
		writeErr = errors.Join(writeErr, json.NewEncoder(file).Encode(m), file.Close())
	}
	return errors.Join(runErr, writeErr)
}

// CheckSampleResult rejects incorrect tree sums before work is acknowledged.
func CheckSampleResult(response any, expected int64) error {
	result, ok := response.(int)
	if !ok || int64(result) != expected {
		return fmt.Errorf("unexpected tree result %v (%T), want %d", response, response, expected)
	}
	return nil
}
