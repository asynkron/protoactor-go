package k8s

import (
	"strings"
	"time"
)

// Option configures a Kubernetes cluster Provider.
type Option func(p *Provider)

// WithNamespace sets the Kubernetes namespace used for pod registration and watching.
// When omitted, the provider falls back to POD_NAMESPACE and then the in-cluster
// service account namespace file.
func WithNamespace(namespace string) Option {
	return func(p *Provider) {
		p.namespace = strings.TrimSpace(namespace)
	}
}

// WithPodName sets the Kubernetes pod name used when registering and deregistering
// a cluster member. When omitted, the provider falls back to POD_NAME and then os.Hostname().
func WithPodName(podName string) Option {
	return func(p *Provider) {
		p.podName = strings.TrimSpace(podName)
	}
}

// WithRetryBackoff sets the initial and maximum backoff durations used when retrying
// failed Kubernetes API calls (registration, watch startup, and watch reconnects).
func WithRetryBackoff(initialBackoff, maxBackoff time.Duration) Option {
	return func(p *Provider) {
		if initialBackoff > 0 {
			p.retryInitialBackoff = initialBackoff
		}
		if maxBackoff > 0 {
			p.retryMaxBackoff = maxBackoff
		}
		if p.retryMaxBackoff > 0 && p.retryInitialBackoff > p.retryMaxBackoff {
			p.retryMaxBackoff = p.retryInitialBackoff
		}
	}
}
