package testkit

import (
	"context"
	"fmt"
	"time"
)

// memberLister is the minimal interface needed from a cluster's member list.
// It allows ExpectMemberToExist to be used without importing the cluster package,
// avoiding import cycles with packages that also use the testkit.
type memberLister interface {
	ContainsMemberID(memberID string) bool
}

// ExpectMemberToExist waits until the supplied member list reports the given member ID.
// A nonpositive timeout defaults to 10 seconds. Errors include the member ID and
// wrap context.DeadlineExceeded. This helper has no caller cancellation context.
func ExpectMemberToExist(members memberLister, memberID string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	return AwaitCondition(context.Background(), func() bool {
		return members.ContainsMemberID(memberID)
	}, timeout, fmt.Sprintf("Member %s was not found within %v", memberID, timeout))
}
