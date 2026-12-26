package actor

import "time"

// NewAllForOneStrategy returns a SupervisorStrategy that restarts or stops all
// children together. Resume affects only the failing child. Escalation passes
// the failure to the parent supervisor.
//
// This strategy is appropriate when children depend on each other and one
// failing could leave the others in an invalid state.
// A zero window is empty; use UnlimitedRetryWindow to count all failures.
func NewAllForOneStrategy(maxRetries int, withinDuration time.Duration, decider DeciderFunc) SupervisorStrategy {
	return NewAllForOneStrategyWithChildDecider(maxRetries, withinDuration, func(_ *PID, reason interface{}) Directive {
		return decider(reason)
	})
}

// NewAllForOneStrategyWithChildDecider uses the failing child and reason to
// decide. Restart and stop affect all children; resume affects only the failing
// child. A zero window is empty; UnlimitedRetryWindow counts all history.
func NewAllForOneStrategyWithChildDecider(maxRetries int, withinDuration time.Duration, decider ChildDeciderFunc) SupervisorStrategy {
	return &allForOneStrategy{
		maxRetries:     maxRetries,
		withinDuration: withinDuration,
		decider:        decider,
	}
}

type allForOneStrategy struct {
	maxRetries     int
	withinDuration time.Duration
	decider        ChildDeciderFunc
}

var _ SupervisorStrategy = &allForOneStrategy{}

// HandleFailure applies restart/stop to siblings and resume to the failing child.
func (strategy *allForOneStrategy) HandleFailure(actorSystem *ActorSystem, supervisor Supervisor, child *PID, stats *RestartStatistics, reason interface{}, message interface{}) {
	directive := strategy.decider(child, reason)
	switch directive {
	case ResumeDirective:
		// resume the failing child
		logFailure(actorSystem, child, reason, directive)
		supervisor.ResumeChildren(child)
	case RestartDirective:
		children := supervisor.Children()
		// try restarting all the children
		if shouldStopAfterFailure(strategy.maxRetries, strategy.withinDuration, stats) {
			logFailure(actorSystem, child, reason, StopDirective)
			supervisor.StopChildren(children...)
		} else {
			logFailure(actorSystem, child, reason, RestartDirective)
			supervisor.RestartChildren(reason, children...)
		}
	case StopDirective:
		children := supervisor.Children()
		// stop all the children without updating retry statistics
		logFailure(actorSystem, child, reason, directive)
		supervisor.StopChildren(children...)
	case EscalateDirective:
		// send failure to parent
		// supervisor mailbox
		// do not log here, log in the parent handling the error
		supervisor.EscalateFailure(reason, message)
	}
}
