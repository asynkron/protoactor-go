package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func runLint() error {
	// Match the repository's existing revive formatter and tool version policy.
	return runCommand("go", "run", "github.com/mgechev/revive@latest", "-formatter", "friendly", "./...")
}

func runCommand(name string, args ...string) error {
	fmt.Printf("Running %s %v\n", name, args)
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}

func startServices() (func() error, error) {
	// A unique project owns only this invocation's containers. Never shut down
	// the developer's default Compose project or reuse its service data.
	dir, err := os.MkdirTemp("", "protoactor-quality-")
	if err != nil {
		return nil, err
	}
	args := []string{"compose", "-f", "internal/quality/compose.yml", "-p", filepath.Base(dir)}
	cleanup := func() error {
		return errors.Join(
			runCommand("docker", append(append([]string{}, args...), "down", "--volumes", "--remove-orphans", "--timeout", "10")...),
			os.Remove(dir),
		)
	}
	if err := runCommand("docker", append(append([]string{}, args...), "up", "-d", "--wait", "--wait-timeout", "120")...); err != nil {
		return nil, errors.Join(err, cleanup())
	}
	return cleanup, nil
}
