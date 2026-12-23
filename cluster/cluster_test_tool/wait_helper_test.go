package cluster_test_tool

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type waitReporter struct {
	testing.TB
	message string
}

func (r *waitReporter) Error(args ...any) { r.message = fmt.Sprint(args...) }

func TestWaitUntilReturnsAfterReportingTimeout(t *testing.T) {
	reporter := &waitReporter{TB: t}
	// An expired timer makes the timeout deterministic. The suite deadline is
	// only a hang guard if WaitUntil resumes polling after reporting failure.
	WaitUntil(reporter, func() bool { return false }, "member missing", -time.Second)
	require.Equal(t, "member missing", reporter.message)
}
