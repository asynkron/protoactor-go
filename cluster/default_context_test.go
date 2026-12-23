package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func TestDefaultContextRequestLogBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const shortPeriod = time.Minute
		const longPeriod = 2 * shortPeriod
		defer func() {
			// The last request rearms a one-shot throttle timer. Fake time stops
			// when this goroutine exits, so finish every timer first, even if an
			// assertion calls FailNow. Wait ensures timers have been installed.
			synctest.Wait()
			time.Sleep(longPeriod)
			synctest.Wait()
		}()
		var output bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelWarn}))
		newContext := func(limit int, period time.Duration) *Cluster {
			system := actor.NewActorSystem(actor.WithLoggerFactory(func(*actor.ActorSystem) *slog.Logger { return logger }))
			t.Cleanup(system.Shutdown)
			c := &Cluster{
				ActorSystem: system,
				PidCache:    NewPidCache(),
				Config: Configure("logs", nil, nil, nil,
					WithMaxNumberOfEventsInRequestLogThrottlePeriod(limit),
					WithRequestsLogThrottlePeriod(period)),
			}
			c.context = newDefaultClusterContext(c)
			return c
		}
		first := newContext(2, shortPeriod)
		second := newContext(1, longPeriod)
		unlimited := newContext(0, 0)
		failed := newContext(2, shortPeriod)
		request := func(ctx Context, identity string) {
			t.Helper()
			// An expired deadline exercises failure logging without lookup or sleeps.
			response, err := ctx.Request(identity, "kind", nil, WithTimeout(-1))
			require.Nil(t, response)
			require.ErrorIs(t, err, context.DeadlineExceeded)
		}
		logs := func(want ...string) {
			t.Helper()
			decoder := json.NewDecoder(&output)
			var identities []string
			for decoder.More() {
				var record struct {
					Level    string
					Identity string
				}
				require.NoError(t, decoder.Decode(&record))
				identities = append(identities, record.Level+":"+record.Identity)
			}
			require.Equal(t, want, identities)
			output.Reset()
		}
		for range 4 {
			request(first, "first")
		}
		for range 2 {
			request(second, "second")
			request(unlimited, "unlimited")
		}
		for range 4 {
			failed.PidCache.Set("failed", "kind", actor.NewPID(failed.ActorSystem.Address(), "missing"))
			response, err := failed.Request("failed", "kind", "message", WithRetryCount(1), WithRetryAction(func(attempt int) int { return attempt + 1 }))
			require.Nil(t, response)
			require.ErrorContains(t, err, "max retries")
		}
		logs("WARN:first", "WARN:first", "WARN:second", "WARN:unlimited", "WARN:unlimited", "ERROR:failed", "ERROR:failed")

		// Fake time proves each configured period, without a wall-clock assertion.
		synctest.Wait()
		time.Sleep(shortPeriod)
		synctest.Wait()
		request(first, "first")
		request(second, "second")
		logs("WARN:first")
		time.Sleep(shortPeriod)
		synctest.Wait()
		request(second, "second")
		logs("WARN:second")
	})
}

func TestDefaultContextFailedRequestPreservesReplacement(t *testing.T) {
	system := actor.NewActorSystem()
	defer system.Shutdown()
	cache := NewPidCache()
	stale := actor.NewPID(system.Address(), "missing")
	replacement := actor.NewPID(system.Address(), "replacement")
	cache.Set("identity", "kind", stale)
	// Replace the entry at the actual send boundary, before the stale PID's
	// dead-letter response completes the future.
	sender := system.Root.Copy().WithSenderMiddleware(func(next actor.SenderFunc) actor.SenderFunc {
		return func(ctx actor.SenderContext, target *actor.PID, envelope *actor.MessageEnvelope) {
			cache.Set("identity", "kind", replacement)
			next(ctx, target, envelope)
		}
	})
	c := &Cluster{ActorSystem: system, Config: Configure("cache", nil, nil, nil), PidCache: cache}
	ctx := newDefaultClusterContext(c)
	response, err := ctx.Request("identity", "kind", "message", WithContext(sender), WithRetryCount(1), WithRetryAction(func(attempt int) int { return attempt + 1 }))
	require.Nil(t, response)
	require.ErrorContains(t, err, "max retries")
	got, found := cache.Get("identity", "kind")
	require.True(t, found)
	require.True(t, replacement.Equal(got))
}
