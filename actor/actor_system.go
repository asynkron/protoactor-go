package actor

import (
	"log/slog"
	"net"
	"strconv"
	"sync"

	"github.com/asynkron/protoactor-go/eventstream"
	"github.com/asynkron/protoactor-go/extensions"
	"github.com/lithammer/shortuuid/v4"
)

// ActorSystem is the runtime environment that hosts actors and manages their
// execution, supervision, and system-wide services.
//
//goland:noinspection GoNameStartsWithPackageName
type ActorSystem struct {
	ProcessRegistry *ProcessRegistryValue
	Root            *RootContext
	EventStream     *eventstream.EventStream
	Guardians       *guardiansValue
	DeadLetter      *deadLetterProcess
	Extensions      *extensions.Extensions
	Config          *Config
	ID              string
	stopper         chan struct{}
	stopOnce        sync.Once
	logger          *slog.Logger
}

// Logger returns the logger associated with the actor system.
func (as *ActorSystem) Logger() *slog.Logger {
	return as.logger
}

// NewLocalPID creates a PID for a local actor with the given id.
func (as *ActorSystem) NewLocalPID(id string) *PID {
	return NewPID(as.ProcessRegistry.Address, id)
}

// Address returns the network address of the actor system.
func (as *ActorSystem) Address() string {
	return as.ProcessRegistry.Address
}

// GetHostPort returns the advertised host and port, or port -1 for a local system.
func (as *ActorSystem) GetHostPort() (host string, port int, err error) {
	addr := as.ProcessRegistry.Address
	if h, p, e := net.SplitHostPort(addr); e != nil {
		if addr != localAddress {
			err = e
		}

		host = localAddress
		port = -1
	} else {
		host = h
		port, err = strconv.Atoi(p)
	}

	return
}

// Shutdown signals that the actor system has stopped. Concurrent calls are safe.
func (as *ActorSystem) Shutdown() {
	as.stopOnce.Do(func() { close(as.stopper) })
}

// IsStopped reports whether shutdown has been signaled.
func (as *ActorSystem) IsStopped() bool {
	select {
	case <-as.stopper:
		return true
	default:
		return false
	}
}

// NewActorSystem creates a new actor system with optional configuration
// options.
func NewActorSystem(options ...ConfigOption) *ActorSystem {
	config := Configure(options...)

	return NewActorSystemWithConfig(config)
}

// NewActorSystemWithConfig creates a new actor system using an explicit
// configuration struct.
func NewActorSystemWithConfig(config *Config) *ActorSystem {
	system := &ActorSystem{}
	system.ID = shortuuid.New()
	system.Config = config
	system.logger = config.LoggerFactory(system)
	system.ProcessRegistry = NewProcessRegistry(system)
	system.Root = NewRootContext(system, EmptyMessageHeader)
	system.Guardians = NewGuardians(system)
	system.EventStream = eventstream.NewEventStream()
	system.DeadLetter = NewDeadLetter(system)
	system.Extensions = extensions.NewExtensions()
	SubscribeSupervision(system)
	system.Extensions.Register(NewMetrics(system, config.MetricsProvider))

	stream := NewEventStreamProcess(system)
	system.ProcessRegistry.Add(stream, "eventstream")
	system.ProcessRegistry.Add(stream, "$eventstream") // Proto.Actor .NET
	system.stopper = make(chan struct{})

	system.Logger().Info("actor system started", slog.String("id", system.ID))

	return system
}
