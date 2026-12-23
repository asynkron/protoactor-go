package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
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

func startServices() ([]string, func() error, error) {
	if err := ensureDocker(); err != nil {
		return nil, nil, err
	}
	// A unique project owns only this invocation's containers. Never shut down
	// the developer's default Compose project or reuse its service data.
	dir, err := os.MkdirTemp("", "protoactor-quality-")
	if err != nil {
		return nil, nil, err
	}
	args := []string{"compose", "-f", "internal/quality/compose.yml", "-p", filepath.Base(dir)}
	cleanup := func() error {
		return errors.Join(
			runCommand("docker", append(append([]string{}, args...), "down", "--volumes", "--remove-orphans", "--timeout", "10")...),
			os.Remove(dir),
		)
	}
	if err := runCommand("docker", append(append([]string{}, args...), "up", "-d", "--wait", "--wait-timeout", "120")...); err != nil {
		return nil, nil, errors.Join(err, cleanup())
	}
	var environment []string
	for _, service := range []struct{ name, port, variable string }{
		{"consul", "8500", "CONSUL_HTTP_ADDR"},
		{"etcd", "2379", "PROTOACTOR_TEST_ETCD_ADDR"},
		{"zookeeper", "2181", "PROTOACTOR_TEST_ZK_ADDR"},
	} {
		output, err := dockerOutput(append(append([]string{}, args...), "port", service.name, service.port)...)
		if err != nil {
			return nil, nil, errors.Join(err, cleanup())
		}
		address, err := serviceAddress(output)
		if err != nil {
			return nil, nil, errors.Join(fmt.Errorf("%s port: %w", service.name, err), cleanup())
		}
		environment = append(environment, service.variable+"="+address)
	}
	return environment, cleanup, nil
}

func serviceAddress(output string) (string, error) {
	address, err := netip.ParseAddrPort(strings.TrimSpace(output))
	if err != nil || !address.Addr().IsLoopback() || address.Port() == 0 {
		return "", fmt.Errorf("expected one bound loopback service address, got %q", output)
	}
	return address.String(), nil
}

func ensureDocker() error {
	osType, err := dockerOutput("info", "--format", "{{.OSType}}")
	if err != nil && runtime.GOOS == "windows" && os.Getenv("DOCKER_HOST") == "" {
		// Only start the installed local Desktop engine selected by the current
		// context. Never switch contexts or start Desktop for a remote daemon.
		endpoint, contextErr := dockerOutput("context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
		if contextErr != nil {
			return errors.Join(err, contextErr)
		}
		if endpoint == "npipe:////./pipe/dockerDesktopLinuxEngine" {
			if startErr := runCommand("docker", "desktop", "start", "--timeout", "120"); startErr != nil {
				return errors.Join(err, startErr)
			}
			// Desktop startup acknowledges the app launch before its engine is
			// necessarily ready. Wait for the server, not just that acknowledgement.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			return waitForLinuxDocker(ctx, func(ctx context.Context) (string, error) {
				return dockerOutputContext(ctx, "info", "--format", "{{.OSType}}")
			})
		}
	}
	if err != nil {
		return fmt.Errorf("Docker engine unavailable; start the configured Linux daemon before quality: %w", err)
	}
	if osType != "linux" {
		return fmt.Errorf("quality services require a Linux Docker engine, got %q", osType)
	}
	return nil
}

func dockerOutput(args ...string) (string, error) {
	return dockerOutputContext(context.Background(), args...)
}

func waitForLinuxDocker(ctx context.Context, probe func(context.Context) (string, error)) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("waiting for Docker Linux engine: %w", errors.Join(err, lastErr))
		}
		osType, err := probe(ctx)
		if ctx.Err() != nil {
			return fmt.Errorf("waiting for Docker Linux engine: %w", errors.Join(ctx.Err(), err, lastErr))
		}
		if err == nil {
			if osType != "linux" {
				return fmt.Errorf("quality services require a Linux Docker engine, got %q", osType)
			}
			return nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for Docker Linux engine: %w", errors.Join(ctx.Err(), lastErr))
		case <-ticker.C:
		}
	}
}

func dockerOutputContext(parent context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker %v: %w; stdout=%q; stderr=%q", args, errors.Join(err, ctx.Err()), output, stderr.String())
	}
	return strings.TrimSpace(string(output)), nil
}
