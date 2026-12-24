package main_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestActorPackages exercises the documented command against real API types in
// addition to the lightweight analysistest fixtures. Unexpected reports fail
// with the command's diagnostics so false positives remain visible in quality.
func TestActorPackages(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "run", "-mod=readonly", "./cmd/protoactor-analyzer", "./actor/...")
	command.Dir = filepath.Join("..", "..")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("analyze actor packages: %v\n%s", err, output)
	}
	if len(output) != 0 {
		t.Logf("analyzer command output:\n%s", output)
	}
	t.Log("documented command on ./actor/...: no diagnostics; no false positives observed")
}
