// Package benchmark defines the shared, versioned actor workload run contract.
// Baseline runs collect no profiles and install no telemetry providers or exporters.
package benchmark

import (
	"errors"
	"flag"
	"fmt"
	"time"
)

// Config contains every effective input to an unattended workload run.
// Size means round trips per client for ping and leaves per tree for spawn.
type Config struct {
	Workload    string        `json:"workload"`
	Preset      string        `json:"preset"`
	Size        int           `json:"size"`
	Parallelism int           `json:"parallelism"`
	Throughput  int           `json:"dispatcher_throughput"`
	Batch       int           `json:"batch"`
	Mailbox     int           `json:"mailbox_capacity"`
	Divisor     int           `json:"tree_divisor"`
	GOMAXPROCS  int           `json:"gomaxprocs"`
	Warmup      int           `json:"warmup_iterations"`
	Repeats     int           `json:"measured_iterations"`
	Timeout     time.Duration `json:"timeout_ns"`
}

// Work records acknowledged work. Ping messages count both directions.
// Spawn Result is the sum across all completed trees.
type Work struct {
	RoundTrips int64 `json:"round_trips"`
	Messages   int64 `json:"individual_messages"`
	Leaves     int64 `json:"leaves"`
	Actors     int64 `json:"actors"`
	Result     int64 `json:"result"`
}

// Add combines disjoint iterations or completed clients/trees.
func (w *Work) Add(other Work) {
	w.RoundTrips += other.RoundTrips
	w.Messages += other.Messages
	w.Leaves += other.Leaves
	w.Actors += other.Actors
	w.Result += other.Result
}

// Preset returns portable fixed inputs, independent of host CPU count.
func Preset(workload, preset string) (Config, error) {
	c := Config{Workload: workload, Preset: preset, Parallelism: 1, Throughput: 300, GOMAXPROCS: 2, Warmup: 1, Repeats: 2, Timeout: 30 * time.Second}
	switch preset {
	case "smoke":
		c.Size = 1000
	case "measure":
		c.Size, c.Repeats, c.Timeout = 100000, 5, 5*time.Minute
	default:
		return Config{}, fmt.Errorf("unknown preset %q (use smoke or measure)", preset)
	}
	switch workload {
	case "ping":
		c.Parallelism, c.Batch, c.Mailbox = 2, 100, 110
		if preset == "smoke" {
			c.Size = 1003 // Exercise the final partial batch.
		} else {
			c.Size, c.Parallelism = 1000000, 4
		}
	case "spawn":
		c.Divisor = 10
	default:
		return Config{}, fmt.Errorf("unknown workload %q", workload)
	}
	return c, nil
}

// Options registers workload flags while leaving legacy example usage opt-in.
type Options struct {
	preset, output string
	values         Config
	flags          *flag.FlagSet
	instrumented   bool
	telemetry      TelemetryOptions
}

// Register adds unattended workload flags to an example's flag set.
func Register(fs *flag.FlagSet) *Options {
	o := &Options{flags: fs}
	fs.StringVar(&o.preset, "preset", "", "unattended workload: smoke or measure (empty keeps legacy example)")
	fs.StringVar(&o.output, "output", "", "optional new JSON file outside the checkout; JSON is always written to stdout")
	fs.IntVar(&o.values.Size, "size", 0, "round trips per client or leaves per tree")
	fs.IntVar(&o.values.Parallelism, "parallelism", 0, "concurrent ping clients or spawn trees")
	fs.IntVar(&o.values.Throughput, "throughput", 0, "dispatcher throughput")
	fs.IntVar(&o.values.Batch, "batch", 0, "ping batch size")
	fs.IntVar(&o.values.Mailbox, "mailbox", 0, "ping mailbox capacity (must exceed batch)")
	fs.IntVar(&o.values.Divisor, "divisor", 0, "spawn tree fan-out (size must be a power of divisor)")
	fs.IntVar(&o.values.GOMAXPROCS, "gomaxprocs", 0, "Go scheduler parallelism")
	fs.IntVar(&o.values.Warmup, "warmup", 0, "unmeasured warm-up iterations")
	fs.IntVar(&o.values.Repeats, "repeats", 0, "measured iterations")
	fs.DurationVar(&o.values.Timeout, "timeout", 0, "whole-run deadline, excluding bounded cleanup")
	fs.BoolVar(&o.instrumented, "instrumented", false, "collect bounded actor telemetry; timings are not baseline measurements")
	fs.IntVar(&o.telemetry.SampleLimit, "telemetry-samples", 32, "first N measured actor receives per run (1..256), with one log each")
	fs.StringVar(&o.telemetry.Endpoint, "telemetry-endpoint", "", "optional HTTP(S) sink for sanitized telemetry JSON (empty disables external export)")
	return o
}

// Enabled reports whether baseline flags were supplied. A missing preset is
// rejected by Resolve instead of silently running the large legacy workload.
func (o *Options) Enabled() bool {
	enabled := false
	o.flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "preset", "output", "size", "parallelism", "throughput", "batch", "mailbox", "divisor", "gomaxprocs", "warmup", "repeats", "timeout", "instrumented", "telemetry-samples", "telemetry-endpoint":
			enabled = true
		}
	})
	return enabled
}

// Resolve applies explicitly supplied flags to the named preset and validates
// all inputs before actor or mailbox allocation.
func (o *Options) Resolve(workload string) (Config, error) {
	c, err := Preset(workload, o.preset)
	if err != nil {
		return c, err
	}
	var invalid error
	o.flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "telemetry-samples", "telemetry-endpoint":
			if !o.instrumented {
				invalid = errors.New("telemetry options require -instrumented")
			}
		case "size":
			c.Size = o.values.Size
		case "parallelism":
			c.Parallelism = o.values.Parallelism
		case "throughput":
			c.Throughput = o.values.Throughput
		case "batch", "mailbox":
			if workload != "ping" {
				invalid = errors.New("batch/mailbox apply only to ping")
			}
			if f.Name == "batch" {
				c.Batch = o.values.Batch
			} else {
				c.Mailbox = o.values.Mailbox
			}
		case "divisor":
			if workload != "spawn" {
				invalid = errors.New("divisor applies only to spawn")
			}
			c.Divisor = o.values.Divisor
		case "gomaxprocs":
			c.GOMAXPROCS = o.values.GOMAXPROCS
		case "warmup":
			c.Warmup = o.values.Warmup
		case "repeats":
			c.Repeats = o.values.Repeats
		case "timeout":
			c.Timeout = o.values.Timeout
		}
	})
	if o.flags.NArg() != 0 {
		invalid = errors.New("baseline accepts no positional arguments")
	}
	if invalid != nil {
		return c, invalid
	}
	if o.instrumented {
		if err := o.telemetry.validate(); err != nil {
			return c, err
		}
	}
	_, err = c.Expected()
	return c, err
}

// Expected validates finite resource bounds and returns independently expected
// work per iteration. Arithmetic is performed in int64 after bounding inputs.
func (c Config) Expected() (Work, error) {
	if c.Preset != "smoke" && c.Preset != "measure" || c.Size < 1 || c.Size > 100000000 || c.Parallelism < 1 || c.Parallelism > 128 ||
		c.GOMAXPROCS < 1 || c.GOMAXPROCS > 256 || c.Throughput < 1 || c.Throughput > 10000 ||
		c.Warmup < 0 || c.Warmup > 20 || c.Repeats < 1 || c.Repeats > 100 ||
		c.Timeout <= 0 || c.Timeout > 10*time.Minute {
		return Work{}, errors.New("invalid size, parallelism, dispatcher, scheduler, iteration count or timeout; see baseline documentation for bounds")
	}
	work := Work{}
	switch c.Workload {
	case "ping":
		if c.Batch < 1 || c.Batch > 10000 || c.Mailbox <= c.Batch || c.Mailbox > 65536 || c.Divisor != 0 ||
			int64(c.Parallelism)*int64(c.Mailbox) > 1000000 {
			return work, errors.New("invalid ping batch/mailbox relationship or aggregate queue capacity")
		}
		work.RoundTrips = int64(c.Size) * int64(c.Parallelism)
		if work.RoundTrips > 100000000 {
			return Work{}, errors.New("ping exceeds 100 million round trips per iteration")
		}
		work.Messages = 2 * work.RoundTrips
	case "spawn":
		if c.Batch != 0 || c.Mailbox != 0 {
			return work, errors.New("spawn uses unbounded tree mailboxes; ping queue options are not applicable")
		}
		actors, sum, err := Tree(c.Size, c.Divisor, 0)
		if err != nil {
			return work, err
		}
		work.Actors = actors * int64(c.Parallelism)
		if work.Actors > 200000 {
			return Work{}, errors.New("spawn exceeds 200000 actors per iteration")
		}
		work.Leaves, work.Result = int64(c.Size)*int64(c.Parallelism), sum*int64(c.Parallelism)
	default:
		return work, fmt.Errorf("unknown workload %q", c.Workload)
	}
	return work, nil
}

// Tree validates tree termination and native-int sum safety, returning its
// actor count and arithmetic-series sum. The legacy example also uses this.
func Tree(size, divisor, first int) (actors, sum int64, err error) {
	if size < 1 || size > 1000000 || divisor < 2 || divisor > 100 || first < 0 || first > 1000000000 {
		return 0, 0, errors.New("invalid tree size, divisor or first value")
	}
	for level := size; ; level /= divisor {
		actors += int64(level)
		if level == 1 {
			break
		}
		if level%divisor != 0 {
			return 0, 0, errors.New("tree size must be an exact power of divisor")
		}
	}
	sum = int64(size) * (2*int64(first) + int64(size) - 1) / 2
	if sum > int64(int(^uint(0)>>1)) {
		return 0, 0, errors.New("tree sum overflows native int")
	}
	return actors, sum, nil
}
