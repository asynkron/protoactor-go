package plugin

import (
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

// PassivationAware is implemented by actors that manage an inactivity deadline.
type PassivationAware interface {
	Init(*actor.ActorSystem, *actor.PID, time.Duration)
	Reset(time.Duration)
	Cancel()
}

// PassivationHolder stops an actor after inactivity. It must not be copied after use.
type PassivationHolder struct {
	mu         sync.Mutex
	timer      *time.Timer
	deadline   time.Time
	generation uint64
	done       bool
}

// Reset renews an active deadline. A cancelled or expired lifecycle stays stopped.
func (holder *PassivationHolder) Reset(duration time.Duration) {
	holder.mu.Lock()
	defer holder.mu.Unlock()
	if holder.timer == nil {
		panic("cannot reset passivation of a non-started actor")
	}
	if !holder.done {
		holder.deadline = time.Now().Add(duration)
		holder.timer.Reset(duration)
	}
}

// Init starts a new lifecycle, cancelling any previous deadline.
func (holder *PassivationHolder) Init(system *actor.ActorSystem, pid *actor.PID, duration time.Duration) {
	holder.mu.Lock()
	defer holder.mu.Unlock()
	if holder.timer != nil {
		holder.timer.Stop()
	}
	holder.generation++
	generation := holder.generation
	holder.done = false
	holder.deadline = time.Now().Add(duration)
	holder.timer = time.AfterFunc(duration, func() {
		holder.mu.Lock()
		defer holder.mu.Unlock()
		if holder.done || holder.generation != generation {
			return
		}
		// Reset can renew a deadline whose previous callback is already queued.
		if time.Now().Before(holder.deadline) {
			return
		}
		holder.done = true
		// Serialize delivery with Cancel and Init so a cancelled lifecycle
		// cannot deliver a stop after either method returns.
		system.Root.Stop(pid)
	})
}

// Cancel releases the deadline and prevents Reset from reviving this lifecycle.
// A stop already delivered before cancellation cannot be recalled.
func (holder *PassivationHolder) Cancel() {
	holder.mu.Lock()
	defer holder.mu.Unlock()
	holder.done = true
	if holder.timer != nil {
		holder.timer.Stop()
	}
}

// PassivationPlugin renews actor passivation on incoming activity.
type PassivationPlugin struct {
	Duration time.Duration
}

// OnStart initializes the actor's inactivity deadline.
func (plugin *PassivationPlugin) OnStart(ctx actor.ReceiverContext) {
	if aware, ok := ctx.Actor().(PassivationAware); ok {
		aware.Init(ctx.ActorSystem(), ctx.Self(), plugin.Duration)
	}
}

// OnOtherMessage cancels passivation when an incarnation ends and renews it for
// other activity. Restarting must cancel the old instance before replacement.
func (plugin *PassivationPlugin) OnOtherMessage(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
	if aware, ok := ctx.Actor().(PassivationAware); ok {
		switch envelope.Message.(type) {
		case *actor.Restarting, *actor.Stopping, *actor.Stopped:
			aware.Cancel()
		default:
			aware.Reset(plugin.Duration)
		}
	}
}
