//go:build dotnet

package actor

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestDotNetSupervisionParity runs equivalent decider and retry-window scenarios
// against the pinned .NET source; missing peers fail rather than skip acceptance.
func TestDotNetSupervisionParity(t *testing.T) {
	fixture := os.Getenv("PROTOACTOR_DOTNET_FIXTURE")
	require.NotEmpty(t, fixture, "canonical quality supplies the pinned .NET supervision peer")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "dotnet", fixture, "supervision").CombinedOutput()
	t.Logf("pinned .NET supervision: %s", output)
	require.NoError(t, err)
	require.Contains(t, string(output), "PASS supervision-deciders-windows")
}
