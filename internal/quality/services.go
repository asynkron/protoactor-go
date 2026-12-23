package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type service struct {
	name     string
	port     string
	variable string
	address  string
	ready    func(string) error
}

// Borrow ready local test services without taking ownership of them. Missing
// services belong to this invocation's Compose project and use dynamic ports.
func startServices() ([]string, func() error, error) {
	services := []service{
		{"consul", "8500", "CONSUL_HTTP_ADDR", "127.0.0.1:8500", func(address string) error {
			return consulReady("http://" + address + "/v1/status/leader")
		}},
		{"etcd", "2379", "PROTOACTOR_TEST_ETCD_ADDR", "127.0.0.1:2379", func(address string) error {
			return etcdReady("http://" + address + "/health")
		}},
		{"zookeeper", "2181", "PROTOACTOR_TEST_ZK_ADDR", "127.0.0.1:8000", zookeeperReady},
	}
	var missing []string
	var missingIndexes []int
	for i, service := range services {
		if err := service.ready(service.address); err != nil {
			missing = append(missing, service.name)
			missingIndexes = append(missingIndexes, i)
		}
	}
	cleanup := func() error { return nil }
	if len(missing) > 0 {
		if err := ensureDocker(); err != nil {
			return nil, nil, err
		}
		dir, err := os.MkdirTemp("", "protoactor-quality-")
		if err != nil {
			return nil, nil, err
		}
		args := []string{"compose", "-f", "internal/quality/compose.yml", "-p", filepath.Base(dir)}
		cleanup = func() error {
			return errors.Join(
				runCommand("docker", append(append([]string{}, args...), "down", "--volumes", "--remove-orphans", "--timeout", "10")...),
				os.Remove(dir),
			)
		}
		up := append(append([]string{}, args...), "up", "-d", "--wait", "--wait-timeout", "120")
		if err := runCommand("docker", append(up, missing...)...); err != nil {
			return nil, nil, errors.Join(err, cleanup())
		}
		for _, i := range missingIndexes {
			service := &services[i]
			output, err := dockerOutput(append(append([]string{}, args...), "port", service.name, service.port)...)
			if err != nil {
				return nil, nil, errors.Join(err, cleanup())
			}
			address, err := serviceAddress(output)
			if err != nil {
				return nil, nil, errors.Join(fmt.Errorf("%s port: %w", service.name, err), cleanup())
			}
			service.address = address
		}
	}
	deadline := time.Now().Add(time.Minute)
	for {
		var problem error
		for _, service := range services {
			if err := service.ready(service.address); err != nil {
				problem = errors.Join(problem, fmt.Errorf("%s: %w", service.name, err))
			}
		}
		if problem == nil {
			var environment []string
			for _, service := range services {
				environment = append(environment, service.variable+"="+service.address)
			}
			return environment, cleanup, nil
		}
		if time.Now().After(deadline) {
			return nil, nil, errors.Join(fmt.Errorf("quality services did not become ready: %w", problem), cleanup())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func serviceAddress(output string) (string, error) {
	address, err := netip.ParseAddrPort(strings.TrimSpace(output))
	if err != nil || !address.Addr().IsLoopback() || address.Port() == 0 {
		return "", fmt.Errorf("expected one bound loopback service address, got %q", output)
	}
	return address.String(), nil
}
