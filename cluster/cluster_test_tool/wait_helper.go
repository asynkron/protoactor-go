package cluster_test_tool

import (
	"runtime/debug"
	"testing"
	"time"
)

// DefaultWaitTimeout is the default duration to wait for test conditions.
const DefaultWaitTimeout = time.Second * 5

// WaitUntil repeatedly checks cond until it returns true or the timeout is reached.
func WaitUntil(t testing.TB, cond func() bool, errorMsg string, timeout time.Duration) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for !cond() {
		select {
		case <-timer.C:
			t.Error(errorMsg)
			debug.PrintStack()
			return
		case <-ticker.C:
		}
	}
}
