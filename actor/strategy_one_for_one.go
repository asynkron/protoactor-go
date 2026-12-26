package actor

import "time"

// NewOneForOneStrategy returns a new Supervisor strategy which applies the fault Directive from the decider
// to the failing child process.
//
// This strategy is applicable if it is safe to handle a single child in isolation from its peers or dependents
// A zero window is empty; use UnlimitedRetryWindow to count all failures.
func NewOneForOneStrategy(maxRetries int, withinDuration time.Duration, decider DeciderFunc) SupervisorStrategy {
	return NewOneForOneStrategyWithChildDecider(maxRetries, withinDuration, func(_ *PID, reason interface{}) Directive {
		return decider(reason)
	})
}

// NewOneForOneStrategyWithChildDecider applies a child-aware decision only to
// the failing child. A zero window is empty; UnlimitedRetryWindow counts all history.
func NewOneForOneStrategyWithChildDecider(maxRetries int, withinDuration time.Duration, decider ChildDeciderFunc) SupervisorStrategy {
	return &oneForOneStrategy{
		maxRetries:     maxRetries,
		withinDuration: withinDuration,
		decider:        decider,
	}
}

type oneForOneStrategy struct {
	maxRetries     int
	withinDuration time.Duration
	decider        ChildDeciderFunc
}

var _ SupervisorStrategy = &oneForOneStrategy{}

// HandleFailure applies the child's directive and retry budget to that child.
func (strategy *oneForOneStrategy) HandleFailure(actorSystem *ActorSystem, supervisor Supervisor, child *PID, stats *RestartStatistics, reason interface{}, message interface{}) {
	directive := strategy.decider(child, reason)

	switch directive {
	case ResumeDirective:
		// resume the failing child
		logFailure(actorSystem, child, reason, directive)
		supervisor.ResumeChildren(child)
	case RestartDirective:
		// try restart the failing child
		if shouldStopAfterFailure(strategy.maxRetries, strategy.withinDuration, stats) {
			logFailure(actorSystem, child, reason, StopDirective)
			supervisor.StopChildren(child)
		} else {
			logFailure(actorSystem, child, reason, RestartDirective)
			supervisor.RestartChildren(reason, child)
		}
	case StopDirective:
		// stop the failing child without updating retry statistics
		logFailure(actorSystem, child, reason, directive)
		supervisor.StopChildren(child)
	case EscalateDirective:
		// send failure to parent
		// supervisor mailbox
		// do not log here, log in the parent handling the error
		supervisor.EscalateFailure(reason, message)
	}
}
