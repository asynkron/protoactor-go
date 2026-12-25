package remote

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/extensions"

	"github.com/asynkron/protoactor-go/actor"
	remotemetrics "github.com/asynkron/protoactor-go/remote/metrics"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var extensionID = extensions.NextExtensionID()

// Remote enables communication between actors across network boundaries.
type Remote struct {
	actorSystem          *actor.ActorSystem
	s                    *grpc.Server
	edpReader            *endpointReader
	edpManager           *endpointManager
	config               *Config
	authenticationSecret string
	kindsMu              sync.RWMutex
	kinds                map[string]*actor.Props
	blocklist            *BlockList
	metrics              *remotemetrics.RemoteMetrics
	metricsEnabled       bool
}

// NewRemote creates a new Remote extension for the given actor system.
// It panics if an endpoint is already configured for that actor system.
func NewRemote(actorSystem *actor.ActorSystem, config *Config) *Remote {
	if config.authenticationSecret != "" {
		if err := config.ValidateAuthentication(); err != nil {
			panic(err)
		}
	}
	if GetRemote(actorSystem) != nil {
		panic("remoting is already configured for this actor system")
	}
	r := &Remote{
		actorSystem:          actorSystem,
		config:               config,
		authenticationSecret: config.authenticationSecret,
		kinds:                make(map[string]*actor.Props),
		blocklist:            NewBlockList(),
	}
	for k, v := range config.Kinds {
		r.kinds[k] = v
	}

	if actorSystem.Config.MetricsEnabled {
		r.metrics = remotemetrics.NewRemoteMetrics(actorSystem.Logger())
		r.metricsEnabled = true
	}

	actorSystem.Extensions.Register(r)

	return r
}

// GetRemote retrieves the Remote extension from the actor system.
//
//goland:noinspection GoUnusedExportedFunction
func GetRemote(actorSystem *actor.ActorSystem) *Remote {
	if actorSystem == nil || actorSystem.Extensions == nil {
		return nil
	}
	r, _ := actorSystem.Extensions.Get(extensionID).(*Remote)
	return r
}

// ExtensionID returns the unique ID of the Remote extension.
func (r *Remote) ExtensionID() extensions.ExtensionID {
	return extensionID
}

// BlockList returns the list of blocked members.
func (r *Remote) BlockList() *BlockList { return r.blocklist }

// Start the remote server.
func (r *Remote) Start() {
	lis, err := net.Listen("tcp", r.config.Address())
	if err != nil {
		panic(fmt.Errorf("failed to listen: %v", err))
	}

	var address string
	if r.config.AdvertisedHost != "" {
		address = r.config.AdvertisedHost
	} else {
		address = lis.Addr().String()
	}

	r.actorSystem.ProcessRegistry.RegisterAddressResolver(r.remoteHandler)
	r.actorSystem.ProcessRegistry.Address = address
	r.Logger().Info("Starting remote with address", slog.String("address", address))

	r.edpManager = newEndpointManager(r)
	r.edpManager.start()

	serverOpts := make([]grpc.ServerOption, 0, len(r.config.ServerOptions)+3)
	serverOpts = append(serverOpts,
		grpc.ChainUnaryInterceptor(r.unaryRecoveryInterceptor),
		grpc.ChainStreamInterceptor(r.streamRecoveryInterceptor),
	)
	if r.config.MaxConcurrentStreams > 0 {
		serverOpts = append(serverOpts, grpc.MaxConcurrentStreams(r.config.MaxConcurrentStreams))
	}
	serverOpts = append(serverOpts, r.config.ServerOptions...)

	r.s = grpc.NewServer(serverOpts...)
	r.edpReader = newEndpointReader(r)
	RegisterRemotingServer(r.s, r.edpReader)
	r.Logger().Info("Starting Proto.Actor server", slog.String("address", address))
	go func() {
		if err := r.s.Serve(lis); err != nil {
			r.Logger().Error("gRPC server stopped", slog.Any("error", err))
		}
	}()
}

func (r *Remote) unaryRecoveryInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (resp interface{}, err error) {
	defer func() {
		if p := recover(); p != nil {
			method := ""
			if info != nil {
				method = info.FullMethod
			}
			r.Logger().Error("gRPC unary handler panicked",
				slog.String("method", method),
				slog.Any("panic", p),
				slog.String("stack", string(debug.Stack())))
			err = status.Error(codes.Internal, "internal server error")
		}
	}()
	return handler(ctx, req)
}

func (r *Remote) streamRecoveryInterceptor(
	srv interface{},
	ss grpc.ServerStream,
	info *grpc.StreamServerInfo,
	handler grpc.StreamHandler,
) (err error) {
	defer func() {
		if p := recover(); p != nil {
			method := ""
			if info != nil {
				method = info.FullMethod
			}
			r.Logger().Error("gRPC stream handler panicked",
				slog.String("method", method),
				slog.Any("panic", p),
				slog.String("stack", string(debug.Stack())))
			err = status.Error(codes.Internal, "internal server error")
		}
	}()
	return handler(srv, ss)
}

// Shutdown stops the remote server. If graceful is true it waits for running
// requests to finish.
func (r *Remote) Shutdown(graceful bool) {
	if r.edpReader != nil {
		r.edpReader.suspend(true)
	}
	if !graceful && r.s != nil {
		r.s.Stop()
	}
	if r.edpManager != nil {
		r.edpManager.stop()
	}
	if r.s == nil {
		return
	}
	if graceful {
		// For some reason GRPC doesn't want to stop
		// Setup timeout as workaround but need to figure out in the future.
		// TODO: grpc not stopping
		c := make(chan bool, 1)
		go func() {
			r.s.GracefulStop()
			c <- true
		}()

		select {
		case <-c:
			r.Logger().Info("Stopped Proto.Actor server")
		case <-time.After(time.Second * 10):
			r.s.Stop()
			r.Logger().Info("Stopped Proto.Actor server", slog.String("err", "timeout"))
		}
	} else {
		r.Logger().Info("Killed Proto.Actor server")
	}
}

// SendMessage delivers the given message to the target PID using remoting.
// A serializerID of -1 selects DefaultSerializerID; other IDs select a registered serializer.
func (r *Remote) SendMessage(pid *actor.PID, header actor.ReadonlyMessageHeader, message interface{}, sender *actor.PID, serializerID int32) {
	rd := &remoteDeliver{
		header:       header,
		message:      message,
		sender:       sender,
		target:       pid,
		serializerID: serializerID,
	}
	r.edpManager.remoteDeliver(rd)
}

// Logger returns the logger used by the Remote extension.
func (r *Remote) Logger() *slog.Logger {
	return r.actorSystem.Logger()
}
