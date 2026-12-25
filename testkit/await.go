package testkit

import (
	"context"
	"fmt"
	"time"
)

var pollInterval = 20 * time.Millisecond

// AwaitCondition evaluates condition immediately, then every 20ms until it succeeds,
// ctx ends, or timeout elapses. A nonpositive timeout defaults to one second.
// Terminal context state observed before or after an evaluation takes precedence
// over success. The synchronous condition must return; cancellation cannot interrupt it.
// Errors wrap context.Canceled or context.DeadlineExceeded for errors.Is. The first
// optional message replaces the diagnostic prefix while preserving that cause.
func AwaitCondition(ctx context.Context, condition func() bool, timeout time.Duration, message ...string) error {
	if timeout <= 0 {
		timeout = time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		if ctx.Err() != nil {
			break
		}
		matched := condition()
		if ctx.Err() != nil {
			break
		}
		if matched {
			return nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollInterval):
		}
	}
	diagnostic := "condition wait canceled"
	if ctx.Err() == context.DeadlineExceeded {
		diagnostic = fmt.Sprintf("condition was not met within %v", timeout)
	}
	if len(message) > 0 {
		diagnostic = message[0]
	}
	return fmt.Errorf("%s: %w", diagnostic, ctx.Err())
}

// AwaitConditionAsync is a blocking convenience wrapper using a background context.
// Despite its name, it does not start a goroutine or accept an asynchronous condition.
func AwaitConditionAsync(condition func() bool, timeout time.Duration, message ...string) error {
	return AwaitCondition(context.Background(), condition, timeout, message...)
}
