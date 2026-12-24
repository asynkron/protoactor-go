package actor

import (
	"context"

	"github.com/asynkron/protoactor-go/ctxext"
)

var lifetimeContextExtensionID = ctxext.NextContextExtensionID()

// actorIncarnation owns the lifetime and identifies an actor instance
// independently of its PID or Actor value. Only the mailbox replaces it.
type actorIncarnation struct {
	lifetime context.Context
	cancel   context.CancelFunc
}

func newActorIncarnation() *actorIncarnation {
	lifetime, cancel := context.WithCancel(context.Background())
	return &actorIncarnation{lifetime: lifetime, cancel: cancel}
}

// ExtensionID identifies the runtime-owned actor lifetime through decorators.
func (*actorIncarnation) ExtensionID() ctxext.ContextExtensionID {
	return lifetimeContextExtensionID
}

func (ctx *actorContext) cancelLifetime() {
	if ctx.incarnation != nil {
		ctx.incarnation.cancel()
	}
}

// LifetimeContext returns the standard Go context for the current actor instance.
// Retrieve it on the actor's turn, then pass the returned context to workers;
// the returned context is safe for concurrent use, while the actor Context is not.
//
// A fresh lifetime exists before Started. It is canceled when the mailbox begins
// processing Stop or Restart, before delivering Stopping or Restarting and before
// stopping children. It remains canceled through child shutdown and Stopped.
// A replacement at the same PID receives a distinct, uncanceled lifetime before
// its Started message. Requesting Stop does not cancel it until Stop is processed;
// Poison retains its position in the user queue before requesting Stop.
//
// Context's interface is unchanged. Decorators that forward Get preserve lifetime
// access. Nil or custom contexts without runtime lifetime support return
// context.Background(), which is never canceled. The lifetime has no deadline or
// message-specific values; derive a worker context to add a timeout or values.
func LifetimeContext(ctx ExtensionContext) context.Context {
	if ctx != nil {
		if incarnation, ok := ctx.Get(lifetimeContextExtensionID).(*actorIncarnation); ok && incarnation != nil {
			return incarnation.lifetime
		}
	}
	return context.Background()
}
