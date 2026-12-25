package remote

import (
	"fmt"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	// Fit eight default batches without resizing during a burst. The ring
	// still grows on demand and starts at 128 KiB on 64-bit systems.
	defaultEndpointWriterQueueSize  = 8192
	defaultEndpointManagerQueueSize = 1024
	defaultMaxBatchEnvelopes        = 10000
	defaultHandshakeTimeout         = 10 * time.Second
	defaultMaxConcurrentStreams     = 1024
)

func defaultConfig() *Config {
	return &Config{
		AdvertisedHost:           "",
		EndpointWriterBatchSize:  1000,
		EndpointManagerBatchSize: 1000,
		EndpointWriterQueueSize:  defaultEndpointWriterQueueSize,
		EndpointManagerQueueSize: defaultEndpointManagerQueueSize,
		MaxBatchEnvelopes:        defaultMaxBatchEnvelopes,
		HandshakeTimeout:         defaultHandshakeTimeout,
		MaxConcurrentStreams:     defaultMaxConcurrentStreams,
		Kinds:                    make(map[string]*actor.Props),
		MaxRetryCount:            5,
	}
}

func newConfig(options ...ConfigOption) *Config {
	config := defaultConfig()
	for _, option := range options {
		option(config)
	}
	// A credentials bundle and transport credentials are mutually exclusive.
	// Keep the original implicit transport only for a default client.
	if len(config.DialOptions) == 0 {
		config.DialOptions = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	}
	return config
}

// Address returns the address of the remote
func (config Config) Address() string {
	return fmt.Sprintf("%v:%v", config.Host, config.Port)
}

// Configure configures the remote
func Configure(host string, port int, options ...ConfigOption) *Config {
	config := newConfig(options...)
	config.Host = host
	config.Port = port

	return config
}

// Config is the configuration for the remote
type Config struct {
	// authenticationSecret is configured only through WithAuthentication.
	authenticationSecret     string
	Host                     string
	Port                     int
	AdvertisedHost           string
	ServerOptions            []grpc.ServerOption
	CallOptions              []grpc.CallOption
	DialOptions              []grpc.DialOption
	EndpointWriterBatchSize  int
	EndpointWriterQueueSize  int
	EndpointManagerBatchSize int
	EndpointManagerQueueSize int
	// MaxBatchEnvelopes bounds inbound batches. A nonpositive value disables the limit.
	MaxBatchEnvelopes int
	// HandshakeTimeout bounds a connection attempt, including the initial response.
	HandshakeTimeout time.Duration
	// MaxConcurrentStreams limits gRPC streams per connection. Zero uses the gRPC default.
	MaxConcurrentStreams uint32
	Kinds                map[string]*actor.Props
	MaxRetryCount        int
}
