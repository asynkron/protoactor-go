package actor

import (
	"errors"
	"log/slog"
	"sync"
)

type guardianRegistry interface {
	Load(key interface{}) (interface{}, bool)
	Store(key, value interface{})
}

type guardiansValue struct {
	actorSystem *ActorSystem
	guardians   guardianRegistry
	mu          sync.Mutex
}

// NewGuardians creates the supervisor registry for an actor system.
func NewGuardians(actorSystem *ActorSystem) *guardiansValue {
	return &guardiansValue{
		actorSystem: actorSystem,
		guardians:   &sync.Map{},
	}
}

func (gs *guardiansValue) getGuardianPid(strategy SupervisorStrategy) *PID {
	if guardian, ok := gs.guardians.Load(strategy); ok {
		return guardian.(*guardianProcess).pid
	}

	gs.mu.Lock()
	if guardian, ok := gs.guardians.Load(strategy); ok {
		gs.mu.Unlock()
		return guardian.(*guardianProcess).pid
	}
	// Creation registers a process, so even an unpublished loser would leak.
	guardian, registered := gs.newGuardian(strategy)
	gs.guardians.Store(strategy, guardian)
	gs.mu.Unlock()
	// Custom log handlers may call back into the actor system.
	if !registered {
		gs.actorSystem.Logger().Error("failed to register guardian process", slog.Any("pid", guardian.pid))
	}
	return guardian.pid
}

// newGuardian registers a guardian and initializes its PID before publication.
func (gs *guardiansValue) newGuardian(strategy SupervisorStrategy) (*guardianProcess, bool) {
	guardian := &guardianProcess{
		strategy:  strategy,
		guardians: gs,
	}
	id := gs.actorSystem.ProcessRegistry.NextID()

	pid, ok := gs.actorSystem.ProcessRegistry.Add(guardian, "guardian"+id)

	guardian.pid = pid
	return guardian, ok
}

type guardianProcess struct {
	guardians *guardiansValue
	pid       *PID
	strategy  SupervisorStrategy
}

var _ Process = &guardianProcess{}

// SendUserMessage ignores user messages because guardians only handle supervision.
func (g *guardianProcess) SendUserMessage(_ *PID, _ interface{}) {}

// SendSystemMessage delegates child failures to the guardian's strategy.
func (g *guardianProcess) SendSystemMessage(_ *PID, message interface{}) {
	if msg, ok := message.(*Failure); ok {
		g.strategy.HandleFailure(g.guardians.actorSystem, g, msg.Who, msg.RestartStats, msg.Reason, msg.Message)
	}
}

// Stop ignores stop requests because guardians live for the actor system's lifetime.
func (g *guardianProcess) Stop(_ *PID) {
	// Ignore
}

// Children panics because guardians do not track their children.
func (g *guardianProcess) Children() []*PID {
	panic(errors.New("guardian does not hold its children PIDs"))
}

// EscalateFailure panics because guardians have no parent supervisor.
func (g *guardianProcess) EscalateFailure(_ interface{}, _ interface{}) {
	panic(errors.New("guardian cannot escalate failure"))
}

// RestartChildren delivers the original reason in each child's Restart message.
func (g *guardianProcess) RestartChildren(reason interface{}, pids ...*PID) {
	for _, pid := range pids {
		pid.sendSystemMessage(g.guardians.actorSystem, &Restart{Reason: reason})
	}
}

// StopChildren sends a stop message to each child.
func (g *guardianProcess) StopChildren(pids ...*PID) {
	for _, pid := range pids {
		pid.sendSystemMessage(g.guardians.actorSystem, stopMessage)
	}
}

// ResumeChildren resumes mailbox processing for each child.
func (g *guardianProcess) ResumeChildren(pids ...*PID) {
	for _, pid := range pids {
		pid.sendSystemMessage(g.guardians.actorSystem, resumeMailboxMessage)
	}
}
