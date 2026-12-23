package cluster

import (
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// GrainCallConfig controls request retries, timeout and sending context.
type GrainCallConfig struct {
	RetryCount  int
	Timeout     time.Duration
	RetryAction func(n int) int
	Context     actor.SenderContext
}

// GrainCallOption customizes one grain call's configuration.
type GrainCallOption func(config *GrainCallConfig)

// DefaultGrainCallConfig returns caller-owned defaults for the given cluster.
func DefaultGrainCallConfig(cluster *Cluster) *GrainCallConfig {
	return NewGrainCallOptions(cluster)
}

// NewGrainCallOptions creates request options using this cluster's defaults.
func NewGrainCallOptions(cluster *Cluster) *GrainCallConfig {
	return &GrainCallConfig{
		// TODO: set default in config
		RetryCount: 3,
		Context:    cluster.ActorSystem.Root,
		Timeout:    cluster.Config.RequestTimeoutTime,
		RetryAction: func(i int) int {
			i++
			time.Sleep(time.Duration(i * i * 50))
			return i
		},
	}
}

// WithTimeout sets the grain call timeout.
func WithTimeout(timeout time.Duration) GrainCallOption {
	return func(config *GrainCallConfig) {
		config.Timeout = timeout
	}
}

// WithRetryCount sets the maximum number of request attempts.
func WithRetryCount(count int) GrainCallOption {
	return func(config *GrainCallConfig) {
		config.RetryCount = count
	}
}

// WithRetryAction sets the action that advances the retry counter.
func WithRetryAction(action func(int) int) GrainCallOption {
	return func(config *GrainCallConfig) {
		config.RetryAction = action
	}
}

// WithContext sets the actor context used to send the request.
func WithContext(ctx actor.SenderContext) GrainCallOption {
	return func(config *GrainCallConfig) {
		config.Context = ctx
	}
}

// ClusterInit supplies the cluster and identity to a newly started grain.
type ClusterInit struct {
	Identity *ClusterIdentity
	Cluster  *Cluster
}
