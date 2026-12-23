package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestServiceAddressRequiresOneBoundLoopbackEndpoint(t *testing.T) {
	for _, address := range []string{"127.0.0.1:41023", "[::1]:41024"} {
		if got, err := serviceAddress(address + "\n"); err != nil || got != address {
			t.Errorf("valid service address %q: got %q, err=%v", address, got, err)
		}
	}
	for _, address := range []string{"", "127.0.0.1:0", "0.0.0.0:41023", "192.0.2.1:41023", "127.0.0.1:70000", "127.0.0.1:41023\n127.0.0.1:41024"} {
		if got, err := serviceAddress(address); err == nil {
			t.Errorf("accepted invalid service address %q as %q", address, got)
		}
	}
}

func TestDockerStartupWaitsForEngineReadiness(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		readyAt := time.Now().Add(30 * time.Second)
		err := waitForLinuxDocker(ctx, func(context.Context) (string, error) {
			if time.Now().Before(readyAt) {
				return "", errors.New("engine still starting after Desktop acknowledged launch")
			}
			return "linux", nil
		})
		if err != nil {
			t.Fatalf("rejected a Linux engine that became ready within the startup deadline: %v", err)
		}
	})
}

func TestDockerStartupDeadlinePreservesProbeFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		probeErr := errors.New("engine pipe unavailable")
		err := waitForLinuxDocker(ctx, func(context.Context) (string, error) {
			return "", probeErr
		})
		if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, probeErr) {
			t.Fatalf("lost the startup deadline or last probe failure: %v", err)
		}
	})
}

func TestDockerStartupRejectsWindowsEngine(t *testing.T) {
	err := waitForLinuxDocker(context.Background(), func(context.Context) (string, error) {
		return "windows", nil
	})
	if err == nil || !strings.Contains(err.Error(), "require a Linux Docker engine") {
		t.Fatalf("accepted an incompatible Docker engine: %v", err)
	}
}

func TestDockerStartupCannotPassAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := waitForLinuxDocker(ctx, func(context.Context) (string, error) {
		cancel()
		return "linux", nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("accepted readiness after startup was cancelled: %v", err)
	}
}
