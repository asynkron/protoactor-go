package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Keep the lint package scope shared by make lint and canonical quality.
func runLint() error {
	list := exec.Command("go", "list", "./...")
	list.Stderr = os.Stderr
	output, err := list.Output()
	if err != nil {
		return fmt.Errorf("list lint packages: %w", err)
	}
	args := []string{"run", "github.com/mgechev/revive@latest", "-formatter", "friendly"}
	for _, pkg := range strings.Fields(string(output)) {
		if !strings.Contains(pkg, "/examples/") && !strings.Contains(pkg, "/persistence") && !strings.Contains(pkg, "/scheduler") {
			args = append(args, pkg)
		}
	}
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("repository lint: %w", err)
	}
	return nil
}
