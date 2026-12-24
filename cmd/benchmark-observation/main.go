// Command benchmark-observation stages sanitized benchmark publication inputs.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func main() {
	if err := execute(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("benchmark-observation", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	manifest := flags.String("manifest", "", "final manifest file from the verified workload runner")
	revision := flags.String("revision", "", "independently selected measured Git SHA")
	directory := flags.String("output-dir", "", "existing private staging directory outside the measured checkout")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *manifest == "" || *revision == "" || *directory == "" {
		return errors.New("supply -manifest, -revision and -output-dir without positional arguments")
	}
	file, err := os.Open(*manifest)
	if err != nil {
		return errors.New("final manifest unavailable")
	}
	m, decodeErr := benchmark.DecodeObservationManifest(file)
	if err := errors.Join(decodeErr, file.Close()); err != nil {
		return err
	}
	_, reused, err := benchmark.StageObservation(*directory, m, *revision)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "Publication input prepared (reused=%t); native fact acceptance and activation remain pending.\n", reused)
	return err
}
