package testkit

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type memberLookup func(string) bool

func (lookup memberLookup) ContainsMemberID(memberID string) bool {
	return lookup(memberID)
}

func TestExpectMemberToExist(t *testing.T) {
	members := map[string]bool{"node1": true}
	lookup := memberLookup(func(memberID string) bool { return members[memberID] })
	for _, timeout := range []time.Duration{time.Second, 0, -time.Second} {
		if err := ExpectMemberToExist(lookup, "node1", timeout); err != nil {
			t.Fatalf("expected requested member with timeout %v: %v", timeout, err)
		}
	}
	err := ExpectMemberToExist(lookup, "missing", 50*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "Member missing was not found within 50ms") {
		t.Fatalf("expected missing-member deadline and diagnostic, got %v", err)
	}
}
