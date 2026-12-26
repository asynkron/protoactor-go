package actor

// NewRestartingStrategy creates a strategy with no retry limit or delay.
func NewRestartingStrategy() SupervisorStrategy {
	return &restartingStrategy{}
}

type restartingStrategy struct{}

var _ SupervisorStrategy = &restartingStrategy{}

// HandleFailure immediately restarts the child with its original failure reason.
func (strategy *restartingStrategy) HandleFailure(actorSystem *ActorSystem, supervisor Supervisor, child *PID, _ *RestartStatistics, reason interface{}, _ interface{}) {
	// always restart
	logFailure(actorSystem, child, reason, RestartDirective)
	supervisor.RestartChildren(reason, child)
}
