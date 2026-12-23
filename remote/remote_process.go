package remote

import (
	"github.com/asynkron/protoactor-go/actor"
)

type process struct {
	pid    *actor.PID
	remote *Remote
}

func newProcess(pid *actor.PID, r *Remote) actor.Process {
	return &process{
		pid:    pid,
		remote: r,
	}
}

var _ actor.Process = &process{}

func (ref *process) SendUserMessage(pid *actor.PID, message interface{}) {
	header, msg, sender := actor.UnwrapEnvelope(message)
	ref.remote.SendMessage(pid, header, msg, sender, -1)
}

func (ref *process) SendSystemMessage(pid *actor.PID, message interface{}) {
	ref.remote.SendMessage(pid, nil, message, nil, -1)
}

func (ref *process) Stop(pid *actor.PID) {
	ref.SendSystemMessage(pid, stopMessage)
}
