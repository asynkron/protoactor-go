package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const dotNetRevision = "6a5706283022e865f0e490e85ec7a7c5f4f891e0"

// runDotNet builds the existing peer from a pinned source checkout, then runs
// tagged interoperability and supervision cases. Ordinary root tests run separately.
func (r *results) runDotNet(environment []string) (problem error) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		return fmt.Errorf("mixed-runtime acceptance requires the .NET 8 SDK (or later) and .NET 8 runtime: %w", err)
	}
	dir, err := os.MkdirTemp("", "protoactor-dotnet-quality-")
	if err != nil {
		return err
	}
	defer func() { problem = errors.Join(problem, os.RemoveAll(dir)) }()
	root := filepath.Join(dir, "source")
	if err := runCommand("git", "init", "--quiet", root); err != nil {
		return err
	}
	if err := runCommand("git", "-C", root, "-c", "credential.interactive=false", "fetch", "--depth=1",
		"https://github.com/asynkron/protoactor-dotnet.git", dotNetRevision); err != nil {
		return fmt.Errorf("fetch pinned .NET peer %s: %w", dotNetRevision, err)
	}
	if err := runCommand("git", "-C", root, "checkout", "--quiet", "--detach", "FETCH_HEAD"); err != nil {
		return err
	}
	output, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(output)) != dotNetRevision {
		return fmt.Errorf("unexpected .NET peer revision %q", strings.TrimSpace(string(output)))
	}
	fixture := filepath.Join(dir, "fixture")
	if err := os.Mkdir(fixture, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"GossipInterop.csproj", "Program.cs", "RemotingInterop.cs", "SupervisionParity.cs"} {
		content, err := os.ReadFile(filepath.Join("cluster", "testdata", "gossip-dotnet", name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(fixture, name), content, 0o600); err != nil {
			return err
		}
	}
	if err := runCommand("dotnet", "build", filepath.Join(fixture, "GossipInterop.csproj"),
		"--configuration", "Release", "--nologo", "-p:TargetFrameworks=net8.0", "-p:ProtoActorDotNetRoot="+root); err != nil {
		return fmt.Errorf("build pinned .NET peer: %w", err)
	}
	fmt.Printf("Mixed-runtime peer revision: %s\n", dotNetRevision)
	environment = append(append([]string{}, environment...),
		"PROTOACTOR_DOTNET_FIXTURE="+filepath.Join(fixture, "bin", "Release", "net8.0", "GossipInterop.dll"))
	var report results
	err = report.runGoTest(environment, []string{"test", "-mod=readonly", "-json", "-vet=all", "-count=1",
		"-p=1", "-timeout=5m", "-tags=dotnet", "-run=^(TestDotNetSupervisionParity|TestDotNetLoopback|TestDotNetClusterRequests|TestDotNetClusterFailover)$",
		"./actor", "./cluster", "./cluster/identitylookup/disthash"})
	r.Counts.Total += report.Counts.Total
	r.Counts.Passed += report.Counts.Passed
	r.Counts.Failed += report.Counts.Failed
	r.Counts.Skipped += report.Counts.Skipped
	r.Failures = append(r.Failures, report.Failures...)
	r.Observations = append(r.Observations, report.Observations...)
	fmt.Printf("Mixed-runtime tests: %d passed, %d failed, %d skipped\n", report.Counts.Passed, report.Counts.Failed, report.Counts.Skipped)
	// An absent or skipped scenario must never masquerade as peer acceptance.
	passed := make(map[string]bool)
	for _, item := range report.Observations {
		passed[item.Test] = item.Status == "passed"
	}
	for _, name := range []string{"TestDotNetSupervisionParity", "TestDotNetLoopback", "TestDotNetClusterRequests", "TestDotNetClusterFailover",
		"TestDotNetClusterFailover/Go_to_.NET", "TestDotNetClusterFailover/.NET_to_Go"} {
		if !passed[name] {
			err = errors.Join(err, fmt.Errorf("required mixed-runtime scenario did not pass: %s", name))
		}
	}
	if report.Counts.Failed != 0 || report.Counts.Skipped != 0 {
		err = errors.Join(err, fmt.Errorf("mixed-runtime acceptance: %d failed, %d skipped", report.Counts.Failed, report.Counts.Skipped))
	}
	return err
}
