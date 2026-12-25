package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runDotNetRemoting is part of native quality, never an agent-session proof.
// Source and build outputs belong to this invocation's temporary directory.
func (r *results) runDotNetRemoting(environment []string) (err error) {
	// Profiles run after this phase and can displace its immediate FAIL line
	// from retained native logs. Repeat bounded diagnostics in the final error.
	defer func() {
		if err != nil && r.diagnostics.text.Len() > 0 {
			err = fmt.Errorf("%w\nretained remoting diagnostics (omitted_bytes=%d): %s", err, r.diagnostics.omitted, r.diagnostics.text.String())
		}
	}()
	if _, err := exec.LookPath("dotnet"); err != nil {
		return fmt.Errorf(".NET 8 SDK/runtime required for live remoting acceptance: %w", err)
	}
	private, err := os.MkdirTemp("", "protoactor-dotnet-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(private)) }()
	source := filepath.Join(private, "source")
	fixture := filepath.Join(private, "fixture")
	if err := os.MkdirAll(fixture, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"GossipInterop.csproj", "Program.cs", "RemotingInterop.cs"} {
		data, err := os.ReadFile(filepath.Join("cluster", "testdata", "gossip-dotnet", name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(fixture, name), data, 0o600); err != nil {
			return err
		}
	}
	// Fetch exactly the assessed public revision, never moving main, an installed
	// package version, or a developer's possibly modified sibling checkout.
	commands := [][]string{
		{"git", "init", "--quiet", source},
		{"git", "-C", source, "fetch", "--quiet", "--depth=1", "https://github.com/asynkron/protoactor-dotnet.git", dotNetRevision},
		{"git", "-C", source, "checkout", "--quiet", "--detach", dotNetRevision},
		{"dotnet", "build", filepath.Join(fixture, "GossipInterop.csproj"), "-c", "Release", "--disable-build-servers", "-p:TargetFrameworks=net8.0", "-p:RemotingOnly=true", "-p:ProtoActorDotNetRoot=" + source},
	}
	for _, command := range commands {
		fmt.Printf("Go/.NET remoting prerequisite: %s (%s)\n", command[0], dotNetRevision)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Env = append(os.Environ(), "DOTNET_NOLOGO=1", "DOTNET_CLI_TELEMETRY_OPTOUT=1")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		err := cmd.Run()
		cancel()
		if err != nil {
			return fmt.Errorf("%s prerequisite for .NET %s: %w", command[0], dotNetRevision, err)
		}
	}
	dll := filepath.Join(fixture, "bin", "Release", "net8.0", "GossipInterop.dll")
	environment = append(append([]string{}, environment...), "PROTOACTOR_DOTNET_INTEROP_DLL="+dll)
	before := len(r.Observations)
	fmt.Printf("Go/.NET remoting acceptance: .NET %s; go test -tags=dotnet -run=^TestDotNetRemoting$ ./remote\n", dotNetRevision)
	if err := r.runGoTest(environment, []string{"test", "-mod=readonly", "-json", "-vet=all", "-count=1", "-timeout=2m", "-tags=dotnet", "-run=^TestDotNetRemoting$", "./remote"}); err != nil {
		return err
	}
	if err := validateDotNetRemoting(r.Observations[before:]); err != nil {
		return err
	}
	fmt.Printf("Go/.NET remoting: TestDotNetRemoting passed against .NET %s\n", dotNetRevision)
	return nil
}

func validateDotNetRemoting(observations []observation) error {
	if len(observations) != 1 || observations[0].Suite != "github.com/asynkron/protoactor-go/remote" ||
		observations[0].Test != "TestDotNetRemoting" || observations[0].Status != "passed" {
		var statuses []string
		for _, result := range observations {
			statuses = append(statuses, result.Suite+"/"+result.Test+"="+result.Status)
		}
		return fmt.Errorf("required live TestDotNetRemoting did not pass exactly once: %s", strings.Join(statuses, ", "))
	}
	return nil
}
