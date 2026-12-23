package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"
)

func runLint() error {
	// Keep make lint and canonical quality on the same tool version and default
	// warning policy. Go's module cache supplies the tool without a PATH install.
	return runCommand("go", "run", "github.com/mgechev/revive@v1.15.0", "-formatter", "friendly", "./...")
}

func prepareServices() error {
	// These are the same development services used by CI. Leave them running
	// for subsequent verification; never tear down another run's services.
	if err := runCommand("docker", "compose", "up", "-d", "--wait", "--wait-timeout", "120", "consul", "etcd", "zookeeper"); err != nil {
		return fmt.Errorf("start integration services (Docker Compose is required): %w", err)
	}
	return checkConsulLeader("http://localhost:8500/v1/status/leader")
}

func runCommand(name string, arguments ...string) error {
	cmd := exec.Command(name, arguments...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, arguments, err)
	}
	return nil
}

func checkConsulLeader(endpoint string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(endpoint)
	if err != nil {
		return fmt.Errorf("Consul leader prerequisite: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Consul leader prerequisite: HTTP %d", response.StatusCode)
	}
	var leader string
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&leader); err != nil {
		return fmt.Errorf("Consul leader prerequisite: invalid response: %w", err)
	}
	if leader == "" {
		return fmt.Errorf("Consul leader prerequisite: no elected leader")
	}
	fmt.Printf("Consul leader ready: %s\n", leader)
	return nil
}
