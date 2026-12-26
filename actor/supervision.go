package actor

import (
	"log/slog"
	"time"
)

// DeciderFunc is a function which is called by a SupervisorStrategy
type DeciderFunc func(reason interface{}) Directive

// ChildDeciderFunc chooses a directive using the failing child and original reason.
type ChildDeciderFunc func(child *PID, reason interface{}) Directive

// SupervisorStrategy is an interface that decides how to handle failing child actors
type SupervisorStrategy interface {
	HandleFailure(actorSystem *ActorSystem, supervisor Supervisor, child *PID, stats *RestartStatistics, reason interface{}, message interface{})
}

// Supervisor is an interface that is used by the SupervisorStrategy to manage child actor lifecycle
type Supervisor interface {
	Children() []*PID
	EscalateFailure(reason interface{}, message interface{})
	// RestartChildren sends a Restart carrying reason to each child.
	RestartChildren(reason interface{}, pids ...*PID)
	StopChildren(pids ...*PID)
	ResumeChildren(pids ...*PID)
}

func logFailure(actorSystem *ActorSystem, child *PID, reason interface{}, directive Directive) {
	actorSystem.Logger().Info("Supervision decision", slog.String("action", directive.String()), slog.Any("child", child), slog.Any("reason", reason))
	actorSystem.EventStream.Publish(&SupervisorEvent{
		Child:     child,
		Reason:    reason,
		Directive: directive,
	})
}

// DefaultDecider is a decider that will always restart the failing child actor
func DefaultDecider(_ interface{}) Directive {
	return RestartDirective
}

var (
	defaultSupervisionStrategy    = NewOneForOneStrategy(10, 10*time.Second, DefaultDecider)
	restartingSupervisionStrategy = NewRestartingStrategy()
)

// DefaultSupervisorStrategy restarts a child up to 10 times in 10 seconds.
func DefaultSupervisorStrategy() SupervisorStrategy {
	return defaultSupervisionStrategy
}

// RestartingSupervisorStrategy always restarts the failing child.
func RestartingSupervisorStrategy() SupervisorStrategy {
	return restartingSupervisionStrategy
}
