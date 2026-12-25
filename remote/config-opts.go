package remote

import (
	"time"

	"google.golang.org/grpc"
)

// ConfigOption configures a Remote instance.
type ConfigOption func(config *Config)

// WithEndpointWriterBatchSize sets the batch size for the endpoint writer
func WithEndpointWriterBatchSize(batchSize int) ConfigOption {
	return func(config *Config) {
		config.EndpointWriterBatchSize = batchSize
	}
}

// WithEndpointWriterQueueSize sets the queue size for the endpoint writer
func WithEndpointWriterQueueSize(queueSize int) ConfigOption {
	return func(config *Config) {
		config.EndpointWriterQueueSize = queueSize
	}
}

// WithEndpointManagerBatchSize sets the batch size for the endpoint manager
func WithEndpointManagerBatchSize(batchSize int) ConfigOption {
	return func(config *Config) {
		config.EndpointManagerBatchSize = batchSize
	}
}

// WithEndpointManagerQueueSize sets the queue size for the endpoint manager
func WithEndpointManagerQueueSize(queueSize int) ConfigOption {
	return func(config *Config) {
		config.EndpointManagerQueueSize = queueSize
	}
}

// WithMaxBatchEnvelopes sets the maximum number of envelopes accepted per inbound MessageBatch.
func WithMaxBatchEnvelopes(limit int) ConfigOption {
	return func(config *Config) {
		config.MaxBatchEnvelopes = limit
	}
}

// WithHandshakeTimeout sets the timeout for the initial remote ConnectRequest/ConnectResponse handshake.
func WithHandshakeTimeout(timeout time.Duration) ConfigOption {
	return func(config *Config) {
		config.HandshakeTimeout = timeout
	}
}

// WithMaxConcurrentStreams sets the gRPC server MaxConcurrentStreams limit.
func WithMaxConcurrentStreams(limit uint32) ConfigOption {
	return func(config *Config) {
		config.MaxConcurrentStreams = limit
	}
}

// WithDialOptions appends dial options for the remote.
// When supplying dial options, include transport credentials or a credentials
// bundle. With no dial options, Configure preserves the default plaintext transport.
func WithDialOptions(options ...grpc.DialOption) ConfigOption {
	return func(config *Config) {
		config.DialOptions = append(config.DialOptions, options...)
	}
}

// WithServerOptions appends server options for the remote.
// gRPC message-size limits apply to the encoded RemoteMessage, including batch
// lookup tables and headers, and also apply to handshake messages.
func WithServerOptions(options ...grpc.ServerOption) ConfigOption {
	return func(config *Config) {
		config.ServerOptions = append(config.ServerOptions, options...)
	}
}

// WithCallOptions appends call options for the remote.
// MaxCallSendMsgSize and MaxCallRecvMsgSize limit encoded RemoteMessage bytes,
// including handshake messages, rather than individual actor payloads.
func WithCallOptions(options ...grpc.CallOption) ConfigOption {
	return func(config *Config) {
		config.CallOptions = append(config.CallOptions, options...)
	}
}

// WithAdvertisedHost sets the advertised host for the remote
func WithAdvertisedHost(address string) ConfigOption {
	return func(config *Config) {
		config.AdvertisedHost = address
	}
}

// WithKinds adds the kinds to the remote
func WithKinds(kinds ...*Kind) ConfigOption {
	return func(config *Config) {
		for _, k := range kinds {
			config.Kinds[k.Kind] = k.Props
		}
	}
}
