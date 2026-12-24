// Command profile-summary analyzes a private pprof artifact and its original
// linked benchmark manifest without running the workload or changing either file.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("profile-summary", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // Flag errors can contain private paths/values.
	manifestPath := flags.String("manifest", "", "original linked run manifest")
	profilePath := flags.String("profile", "", "private finalized pprof artifact")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *manifestPath == "" || *profilePath == "" {
		_, _ = fmt.Fprintln(stderr, "usage: profile-summary -manifest <manifest> -profile <artifact>")
		return 2
	}
	summary := benchmark.ProfileSummary{SchemaVersion: "protoactor.profile-summary.v1", Status: "invalid_manifest"}
	manifest, ok := readManifest(*manifestPath)
	if ok {
		summary = benchmark.SummarizeProfile(*profilePath, manifest)
	}
	if err := json.NewEncoder(stdout).Encode(summary); err != nil {
		_, _ = fmt.Fprintln(stderr, "summary output failed")
		return 1
	}
	if summary.Status != "valid" {
		return 1
	}
	return 0
}

func readManifest(path string) (benchmark.Manifest, bool) {
	var manifest benchmark.Manifest
	file, err := os.Open(path)
	if err != nil {
		return manifest, false
	}
	defer file.Close()
	const limit = 1 << 20
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return manifest, false
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, &manifest) != nil {
		return manifest, false
	}
	return manifest, true
}
