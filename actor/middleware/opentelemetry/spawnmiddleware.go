package opentelemetry

import (
	"log/slog"

	"github.com/asynkron/protoactor-go/actor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// SpawnMiddleware propagates the active parent span into spawned child actors before Started is delivered.
func SpawnMiddleware() actor.SpawnMiddleware {
	return func(next actor.SpawnFunc) actor.SpawnFunc {
		return func(actorSystem *actor.ActorSystem, id string, props *actor.Props, parentContext actor.SpawnerContext) (*actor.PID, error) {
			self := parentContext.Self()
			var parentSpan trace.Span
			var parentState *spanState
			if self != nil {
				if extensions, ok := parentContext.(actor.ExtensionContext); ok {
					parentState = ensureSpanState(extensions)
					parentSpan = parentState.active
					props = props.Clone(actor.WithOnInit(func(c actor.Context) {
						c.Set(&parentSpanExt{span: parentSpan})
						c.Set(&spanState{parent: &parentState.stopping})
					}))
				}
			}

			pid, err := next(actorSystem, id, props, parentContext)
			if err != nil {
				actorSystem.Logger().Debug("SPAWN got error trying to spawn", slog.Any("self", self), slog.Any("actor", parentContext.Actor()), slog.Any("error", err))
				return pid, err
			}

			if self != nil {
				if parentSpan != nil {
					parentSpan.SetAttributes(attribute.String("SpawnPID", pid.String()))
					actorSystem.Logger().Debug("SPAWN found active span", slog.Any("self", self), slog.Any("actor", parentContext.Actor()), slog.Any("spawned-pid", pid))
				} else {
					actorSystem.Logger().Debug("SPAWN no active span on parent", slog.Any("self", self), slog.Any("actor", parentContext.Actor()), slog.Any("spawned-pid", pid))
				}
			} else {
				actorSystem.Logger().Debug("SPAWN no parent pid", slog.Any("self", self))
			}
			return pid, err
		}
	}
}
