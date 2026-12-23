package testkit

import (
	"testing"
	"time"
)

func TestAwaitConditionSuccess(t *testing.T) {
	conditions := []bool{false, false, true}
	err := AwaitConditionAsync(func() bool {
		ready := conditions[0]
		conditions = conditions[1:]
		return ready
	}, time.Second)
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
}

func TestAwaitConditionTimeout(t *testing.T) {
	err := AwaitConditionAsync(func() bool { return false }, 50*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}
