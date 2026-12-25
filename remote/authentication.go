package remote

import (
	"context"
	"crypto/subtle"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const authenticationMetadataKey = "protoactor-remoting-token"

// WithAuthentication configures the shared credential for inbound and outbound
// remoting streams. All cluster members and clients must use the same secret.
// Use at least 32 randomly generated printable ASCII characters. Protect the
// credential with TLS or an encrypted private network; it is a bearer token.
// An empty or invalid secret panics when the option is applied, even for standalone use.
func WithAuthentication(secret string) ConfigOption {
	return func(config *Config) {
		config.authenticationSecret = secret
		if err := config.ValidateAuthentication(); err != nil {
			panic(err)
		}
	}
}

// ValidateAuthentication reports whether authentication is configured with a
// valid secret. Cluster construction requires this; standalone remoting may
// omit WithAuthentication for compatibility on trusted networks.
func (config *Config) ValidateAuthentication() error {
	if config == nil || len(config.authenticationSecret) < 32 || len(config.authenticationSecret) > 4096 {
		return errors.New("remoting authentication requires a 32-4096 character secret; configure remote.WithAuthentication")
	}
	for _, character := range config.authenticationSecret {
		if character < '!' || character > '~' {
			return errors.New("remoting authentication secret must contain only printable non-space ASCII characters")
		}
	}
	return nil
}

// AuthenticationEnabled reports whether the endpoint was constructed with a
// valid shared credential. Later changes to Config do not change this policy.
func (r *Remote) AuthenticationEnabled() bool {
	return r != nil && r.authenticationSecret != ""
}

func (r *Remote) authenticate(ctx context.Context) error {
	if r.authenticationSecret == "" {
		return nil // Explicitly standalone remoting; clusters require authentication.
	}
	incoming, _ := metadata.FromIncomingContext(ctx)
	values := incoming.Get(authenticationMetadataKey)
	if len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), []byte(r.authenticationSecret)) != 1 {
		return status.Error(codes.Unauthenticated, "remoting authentication required")
	}
	return nil
}
