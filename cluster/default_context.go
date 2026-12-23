// Copyright (C) 2017 - 2024 Asynkron.se <http://www.asynkron.se>

package cluster

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/remote"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// ContextProducer constructs a cluster request context.
type ContextProducer func(*Cluster) Context

// DefaultContext resolves and caches PIDs for cluster requests.
type DefaultContext struct {
	cluster            *Cluster
	requestLogThrottle actor.ShouldThrottle
}

var _ Context = (*DefaultContext)(nil)

// Creates a new DefaultContext value and returns
// a pointer to its memory address as a Context.
func newDefaultClusterContext(cluster *Cluster) Context {
	clusterContext := DefaultContext{
		cluster:            cluster,
		requestLogThrottle: cluster.Config.ToClusterContextConfig(cluster.Logger()).requestLogThrottle,
	}

	return &clusterContext
}

// Request sends a cluster request and retries lookup or delivery failures.
func (dcc *DefaultContext) Request(identity, kind string, message interface{}, opts ...GrainCallOption) (interface{}, error) {
	var err error

	var resp interface{}

	var counter int
	callConfig := NewGrainCallOptions(dcc.cluster)
	for _, option := range opts {
		option(callConfig)
	}

	senderContext := callConfig.Context

	start := time.Now()

	logger := dcc.cluster.Logger()
	if logger.Enabled(context.Background(), slog.LevelDebug) {
		logger.Debug("Requesting", slog.String("identity", identity), slog.String("kind", kind), slog.String("type", fmt.Sprintf("%T", message)), slog.Any("message", message))
	}

	// Create a timeout context for the retry loop.
	ttl := callConfig.Timeout

	ctx, cancel := context.WithTimeout(context.Background(), ttl)
	defer cancel()

	var fromCache bool
	var pid *actor.PID

selectloop:
	for {
		select {
		case <-ctx.Done():
			// TODO: handler throttling and messaging here
			err = fmt.Errorf("request failed: %w", ctx.Err())

			break selectloop
		default:
			if counter >= callConfig.RetryCount {
				err = fmt.Errorf("have reached max retries: %v", callConfig.RetryCount)

				break selectloop
			}
			pid, fromCache = dcc.getPid(identity, kind)
			if pid == nil {
				dcc.cluster.Logger().Debug("Requesting PID from IdentityLookup but got nil", slog.String("identity", identity), slog.String("kind", kind))
				counter = callConfig.RetryAction(counter)
				if dcc.cluster.metricsEnabled {
					metricsContext := context.Background()
					attrs := append(
						actor.SystemLabels(dcc.cluster.ActorSystem),
						attribute.String("clusterkind", kind),
						attribute.String("messagetype", actor.MessageName(message)),
					)
					dcc.cluster.metrics.ClusterRequestRetryCount.Add(metricsContext, 1, metric.WithAttributes(attrs...))
				}
				continue
			}

			// TODO: why is err != nil when res != nil?
			resp, err = senderContext.RequestFuture(pid, message, ttl).Result()
			if resp != nil {
				break selectloop
			}
			if err != nil {
				if dcc.requestLogThrottle() != actor.Closed {
					logger.Error("cluster.RequestFuture failed", slog.String("identity", identity), slog.String("kind", kind), slog.Any("error", err), slog.Any("pid", pid))
				}
				switch err {
				case actor.ErrTimeout, remote.ErrTimeout, actor.ErrDeadLetter, remote.ErrDeadLetter:
					counter = callConfig.RetryAction(counter)
					dcc.cluster.PidCache.RemoveByValue(identity, kind, pid)
					if dcc.cluster.metricsEnabled {
						metricsContext := context.Background()
						attrs := append(
							actor.SystemLabels(dcc.cluster.ActorSystem),
							attribute.String("clusterkind", kind),
							attribute.String("messagetype", actor.MessageName(message)),
						)
						dcc.cluster.metrics.ClusterRequestRetryCount.Add(metricsContext, 1, metric.WithAttributes(attrs...))
					}
					continue
				default:
					break selectloop
				}
			}
		}
	}

	totalTime := time.Since(start)
	if dcc.cluster.metricsEnabled {
		metricsContext := context.Background()
		source := "IIdentityLookup"
		if fromCache {
			source = "PidCache"
		}
		attrs := append(
			actor.SystemLabels(dcc.cluster.ActorSystem),
			attribute.String("clusterkind", kind),
			attribute.String("messagetype", actor.MessageName(message)),
			attribute.String("pidsource", source),
		)
		dcc.cluster.metrics.ClusterRequestDuration.Record(metricsContext, totalTime.Seconds(), metric.WithAttributes(attrs...))
	}

	if contextError := ctx.Err(); contextError != nil && dcc.requestLogThrottle() != actor.Closed {
		// context timeout exceeded, report and return
		dcc.cluster.Logger().Warn("Request retried but failed", slog.String("identity", identity), slog.String("kind", kind), slog.Duration("duration", totalTime))
	}

	return resp, err
}

// RequestFuture resolves a PID with retries and returns its request future.
func (dcc *DefaultContext) RequestFuture(identity string, kind string, message interface{}, opts ...GrainCallOption) (actor.Future, error) {
	var counter int
	callConfig := NewGrainCallOptions(dcc.cluster)
	for _, option := range opts {
		option(callConfig)
	}

	senderContext := callConfig.Context

	logger := dcc.cluster.Logger()
	if logger.Enabled(context.Background(), slog.LevelDebug) {
		logger.Debug("Requesting future", slog.String("identity", identity), slog.String("kind", kind), slog.String("type", fmt.Sprintf("%T", message)), slog.Any("message", message))
	}

	// Create a timeout context for the retry loop.
	ttl := callConfig.Timeout

	ctx, cancel := context.WithTimeout(context.Background(), ttl)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			// TODO: handler throttling and messaging here
			err := fmt.Errorf("request failed: %w", ctx.Err())
			return nil, err
		default:
			if counter >= callConfig.RetryCount {
				return nil, fmt.Errorf("have reached max retries: %v", callConfig.RetryCount)
			}

			pid, _ := dcc.getPid(identity, kind)
			if pid == nil {
				dcc.cluster.Logger().Debug("Requesting PID from IdentityLookup but got nil", slog.String("identity", identity), slog.String("kind", kind))
				counter = callConfig.RetryAction(counter)
				if dcc.cluster.metricsEnabled {
					metricsContext := context.Background()
					attrs := append(
						actor.SystemLabels(dcc.cluster.ActorSystem),
						attribute.String("clusterkind", kind),
						attribute.String("messagetype", actor.MessageName(message)),
					)
					dcc.cluster.metrics.ClusterRequestRetryCount.Add(metricsContext, 1, metric.WithAttributes(attrs...))
				}
				continue
			}

			future := senderContext.RequestFuture(pid, message, ttl)
			return future, nil
		}
	}
}

// gets the cached PID for the given identity
// it can return nil if none is found.
func (dcc *DefaultContext) getPid(identity, kind string) (*actor.PID, bool) {
	if pid, ok := dcc.cluster.PidCache.Get(identity, kind); ok {
		return pid, true
	}

	var pid *actor.PID
	if dcc.cluster.metricsEnabled {
		start := time.Now()
		pid = dcc.cluster.Get(identity, kind)
		if pid != nil {
			dcc.cluster.PidCache.Set(identity, kind, pid)
		}
		elapsed := time.Since(start)
		metricsContext := context.Background()
		attrs := append(
			actor.SystemLabels(dcc.cluster.ActorSystem),
			attribute.String("clusterkind", kind),
		)
		dcc.cluster.metrics.ClusterResolvePidDuration.Record(metricsContext, elapsed.Seconds(), metric.WithAttributes(attrs...))
	} else {
		pid = dcc.cluster.Get(identity, kind)
		if pid != nil {
			dcc.cluster.PidCache.Set(identity, kind, pid)
		}
	}

	return pid, false
}
