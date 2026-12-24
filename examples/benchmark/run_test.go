package benchmark

import (
	"context"
	"errors"
	"flag"
	"io"
	"testing"
	"time"
)

func TestConfigurationRejectsUnsafeInputs(t *testing.T) {
	for _, test := range []struct {
		name, workload string
		args           []string
	}{
		{"missing preset", "ping", []string{"-size=10"}},
		{"unknown preset", "ping", []string{"-preset=no"}},
		{"zero work", "ping", []string{"-preset=smoke", "-size=0"}},
		{"overflow input", "ping", []string{"-preset=smoke", "-size=2147483647"}},
		{"queue cannot hold batch", "ping", []string{"-preset=smoke", "-mailbox=100"}},
		{"aggregate queue", "ping", []string{"-preset=smoke", "-parallelism=128", "-mailbox=65536"}},
		{"nonterminating tree", "spawn", []string{"-preset=smoke", "-divisor=1"}},
		{"truncated tree", "spawn", []string{"-preset=smoke", "-size=99"}},
		{"actor ceiling", "spawn", []string{"-preset=smoke", "-size=1000000"}},
		{"negative warmup", "spawn", []string{"-preset=smoke", "-warmup=-1"}},
		{"no repeats", "spawn", []string{"-preset=smoke", "-repeats=0"}},
		{"unbounded deadline", "spawn", []string{"-preset=smoke", "-timeout=0"}},
		{"wrong option", "spawn", []string{"-preset=smoke", "-batch=0"}},
		{"positional argument", "ping", []string{"-preset=smoke", "extra"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fs := flag.NewFlagSet(test.name, flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			o := Register(fs)
			if err := fs.Parse(test.args); err != nil {
				t.Fatal(err)
			}
			if !o.Enabled() {
				t.Fatal("baseline flags did not opt in")
			}
			if _, err := o.Resolve(test.workload); err == nil {
				t.Fatal("unsafe configuration accepted")
			}
		})
	}
	// This input fits the supported tree bound but its sum overflows even
	// int64 if multiplication is attempted before bounding the first value.
	if _, _, err := Tree(100, 10, int(^uint(0)>>1)); err == nil {
		t.Fatal("overflowing tree sum accepted")
	}
}

func TestRunRejectsIncompleteWorkAndExcludesWarmup(t *testing.T) {
	c, err := Preset("ping", "smoke")
	if err != nil {
		t.Fatal(err)
	}
	// A controlled workload supplies known durations and work. These are not
	// speed assertions: the runner must preserve, not remeasure, this boundary.
	c.Size, c.Parallelism, c.Warmup, c.Repeats = 3, 1, 1, 2
	start := time.Now().UTC()
	complete := func(context.Context, Config) (Sample, error) {
		return Sample{StartedAt: start, EndedAt: start.Add(7 * time.Nanosecond), ElapsedNS: 7, SetupNS: 100, TeardownNS: 200, Completed: Work{RoundTrips: 3, Messages: 6}}, nil
	}
	m, err := Run(context.Background(), c, Environment{}, complete)
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != "success" || m.Completed != (Work{RoundTrips: 6, Messages: 12}) || m.ElapsedNS != 14 || len(m.Warmup) != 1 || len(m.Samples) != 2 {
		t.Fatalf("incorrect measured accounting: %+v", m)
	}
	incomplete := func(ctx context.Context, c Config) (Sample, error) {
		sample, err := complete(ctx, c)
		sample.Completed.Messages--
		return sample, err
	}
	failed, err := Run(context.Background(), c, Environment{}, incomplete)
	if err == nil || failed.Status != "failed" || len(failed.Samples) != 0 {
		t.Fatalf("incomplete warmup was accepted: %+v, %v", failed, err)
	}
	c.Warmup = 0
	failed, err = Run(context.Background(), c, Environment{}, incomplete)
	if err == nil || failed.Status != "failed" || len(failed.Samples) != 1 || failed.Samples[0].Status != "failed" {
		t.Fatalf("incomplete measured work was accepted: %+v, %v", failed, err)
	}
	if m.RunID == failed.RunID || len(m.RunID) != 32 {
		t.Fatal("run IDs are not distinct")
	}
}

func TestRunPreservesCompletedWorkWithinOneClockTick(t *testing.T) {
	c, _ := Preset("ping", "smoke")
	c.Size, c.Parallelism, c.Warmup, c.Repeats = 3, 1, 1, 1
	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for _, elapsed := range []int64{0, -1} {
		m, err := Run(context.Background(), c, Environment{}, func(context.Context, Config) (Sample, error) {
			// Model clock granularity deterministically, without sleeping or
			// depending on the machine's speed. Actor work is covered by app tests.
			return Sample{StartedAt: start, EndedAt: start, ElapsedNS: elapsed, Completed: Work{RoundTrips: 3, Messages: 6}}, nil
		})
		if elapsed < 0 {
			if err == nil || m.Status != "failed" {
				t.Fatalf("negative duration accepted: %+v, %v", m, err)
			}
			continue
		}
		if err != nil || m.Status != "success" || m.Completed != (Work{RoundTrips: 3, Messages: 6}) || m.ElapsedNS != 0 || len(m.Warmup) != 1 || len(m.Samples) != 1 {
			t.Fatalf("completed sub-tick work rejected or timing fabricated: %+v, %v", m, err)
		}
	}
}

func TestRunCancellationAndCleanupFailureCannotSucceed(t *testing.T) {
	c, _ := Preset("ping", "smoke")
	c.Warmup = 0
	ctx, cancel := context.WithCancel(context.Background())
	iteration := func(ctx context.Context, _ Config) (Sample, error) {
		cancel()
		<-ctx.Done()
		return Sample{}, ctx.Err()
	}
	m, err := Run(ctx, c, Environment{}, iteration)
	if !errors.Is(err, context.Canceled) || m.Status != "failed" || len(m.Samples) != 1 {
		t.Fatalf("cancellation accepted: %+v, %v", m, err)
	}
	cleanupFailure := errors.New("cleanup did not join")
	m, err = Run(context.Background(), c, Environment{}, func(context.Context, Config) (Sample, error) {
		return Sample{}, cleanupFailure
	})
	if !errors.Is(err, cleanupFailure) || m.Status != "failed" {
		t.Fatalf("cleanup failure accepted: %+v, %v", m, err)
	}
	// A negative parent deadline is already expired; no machine-speed race.
	expired, stop := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer stop()
	m, err = Run(expired, c, Environment{}, func(context.Context, Config) (Sample, error) {
		t.Fatal("expired run allocated workload")
		return Sample{}, nil
	})
	if !errors.Is(err, context.DeadlineExceeded) || m.Status != "failed" {
		t.Fatalf("expired deadline accepted: %+v, %v", m, err)
	}
	c.Timeout = time.Nanosecond
	m, err = Run(context.Background(), c, Environment{}, func(ctx context.Context, _ Config) (Sample, error) {
		<-ctx.Done()
		return Sample{}, ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) || m.Status != "failed" {
		t.Fatalf("whole-run deadline was not enforced: %+v, %v", m, err)
	}
}
