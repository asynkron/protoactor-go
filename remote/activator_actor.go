package remote

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"context"
	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Register makes props available for activation under kind.
func (r *Remote) Register(kind string, props *actor.Props) {
	r.kindsMu.Lock()
	r.kinds[kind] = props
	r.kindsMu.Unlock()
}

// GetKnownKinds returns a snapshot of the registered kind names.
func (r *Remote) GetKnownKinds() []string {
	r.kindsMu.RLock()
	keys := make([]string, 0, len(r.kinds))
	for k := range r.kinds {
		keys = append(keys, k)
	}
	r.kindsMu.RUnlock()
	return keys
}

func (r *Remote) getKind(kind string) (*actor.Props, bool) {
	r.kindsMu.RLock()
	props, ok := r.kinds[kind]
	r.kindsMu.RUnlock()
	return props, ok
}

type activator struct {
	remote *Remote
}

// ErrActivatorUnavailable : this error will not panic the Activator.
// It simply tells Partition this Activator is not available
// Partition will then find next available Activator to spawn
var ErrActivatorUnavailable = &ActivatorError{ResponseStatusCodeUNAVAILABLE.ToInt32(), true}

// ActivatorError represents an error returned from the activator and controls
// whether the activator should panic when it occurs.
type ActivatorError struct {
	Code       int32
	DoNotPanic bool
}

// Error returns the status code as text.
func (e *ActivatorError) Error() string {
	return fmt.Sprint(e.Code)
}

// ActivatorForAddress returns a PID for the activator at the given address
func (r *Remote) ActivatorForAddress(address string) *actor.PID {
	pid := actor.NewPID(address, "activator")
	return pid
}

// SpawnFuture spawns a remote actor and returns a Future that completes once the actor is started
func (r *Remote) SpawnFuture(address, name, kind string, timeout time.Duration) actor.Future {
	activator := r.ActivatorForAddress(address)
	f := r.actorSystem.Root.RequestFuture(activator, &ActorPidRequest{
		Name: name,
		Kind: kind,
	}, timeout)
	return f
}

// Spawn spawns a remote actor of a given type at a given address
func (r *Remote) Spawn(address, kind string, timeout time.Duration) (*ActorPidResponse, error) {
	return r.SpawnNamed(address, "", kind, timeout)
}

// SpawnNamed spawns a named remote actor of a given type at a given address
func (r *Remote) SpawnNamed(address, name, kind string, timeout time.Duration) (*ActorPidResponse, error) {
	res, err := r.SpawnFuture(address, name, kind, timeout).Result()
	if err != nil {
		return nil, err
	}
	switch msg := res.(type) {
	case *ActorPidResponse:
		return msg, nil
	default:
		return nil, errors.New("remote: Unknown response when remote activating")
	}
}

func newActivatorActor(remote *Remote) actor.Producer {
	return func() actor.Actor {
		return &activator{
			remote: remote,
		}
	}
}

// Receive handles ping and activation requests without restarting for invalid kinds.
func (a *activator) Receive(ctx actor.Context) {
	switch msg := ctx.Message().(type) {
	case *actor.Started:
		ctx.Logger().Info("Started Activator")
	case *Ping:
		ctx.Respond(&Pong{})
	case *ActorPidRequest:
		props, ok := a.remote.getKind(msg.Kind)

		// If props do not exist, log and return an error response without panicking
		// (panicking would restart the activator and stop all active remote children).
		if !ok || props == nil {
			ctx.Logger().Error("no Props found for kind", slog.String("kind", msg.Kind))
			response := &ActorPidResponse{
				StatusCode: ResponseStatusCodeERROR.ToInt32(),
			}
			ctx.Respond(response)
			return
		}

		name := msg.Name

		// unnamed actor, assign auto ExtensionID
		if name == "" {
			name = ctx.ActorSystem().ProcessRegistry.NextID()
		}

		pid, err := ctx.SpawnNamed(props, "Remote$"+name)

		if err == nil {
			if a.remote.metricsEnabled {
				attrs := append(actor.SystemLabels(a.remote.actorSystem), attribute.String("kind", msg.Kind))
				a.remote.metrics.RemoteActorSpawnCount.Add(context.Background(), 1, metric.WithAttributes(attrs...))
			}

			response := &ActorPidResponse{Pid: pid}
			ctx.Respond(response)
		} else if err == actor.ErrNameExists {
			response := &ActorPidResponse{
				Pid:        pid,
				StatusCode: ResponseStatusCodePROCESSNAMEALREADYEXIST.ToInt32(),
			}
			ctx.Respond(response)
		} else if aErr, ok := err.(*ActivatorError); ok {
			response := &ActorPidResponse{
				StatusCode: aErr.Code,
			}
			ctx.Respond(response)
			if !aErr.DoNotPanic {
				panic(err)
			}
		} else {
			ctx.Logger().Error("Activator failed to spawn actor", slog.String("kind", msg.Kind), slog.String("name", name), slog.Any("error", err))
			response := &ActorPidResponse{
				StatusCode: ResponseStatusCodeERROR.ToInt32(),
			}
			ctx.Respond(response)
		}
	case actor.SystemMessage, actor.AutoReceiveMessage:
		// ignore
	default:
		ctx.Logger().Error("Activator received unknown message", slog.Any("message", msg))
	}
}
