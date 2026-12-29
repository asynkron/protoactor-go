package actor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asynkron/protoactor-go/ctxext"
	"github.com/asynkron/protoactor-go/metrics"
	"github.com/emirpasic/gods/stacks/linkedliststack"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	stateAlive int32 = iota
	stateRestarting
	stateStopping
	stateStopped
)

type receiveTimeoutTriggered struct {
	gen uint64
}

type actorContextExtras struct {
	children              PIDSet
	receiveTimeoutMu      sync.Mutex
	receiveTimeoutTimer   *time.Timer
	receiveTimeoutGen     uint64
	receiveTimeoutStopped bool
	rs                    *RestartStatistics
	stash                 *linkedliststack.Stack
	watchers              PIDSet
	context               Context
	extensions            *ctxext.ContextExtensions
}

func newActorContextExtras(ctx Context) *actorContextExtras {
	return &actorContextExtras{
		context:    ctx,
		extensions: ctxext.NewContextExtensions(),
	}
}

func (ctxExt *actorContextExtras) restartStats() *RestartStatistics {
	// lazy initialize the child restart stats if this is the first time
	// further mutations are handled within "restart"
	if ctxExt.rs == nil {
		ctxExt.rs = NewRestartStatistics()
	}

	return ctxExt.rs
}

func (ctxExt *actorContextExtras) armReceiveTimeoutTimer(d time.Duration, fn func(gen uint64)) {
	ctxExt.receiveTimeoutMu.Lock()
	if ctxExt.receiveTimeoutTimer != nil {
		if ctxExt.receiveTimeoutStopped || ctxExt.receiveTimeoutTimer.Stop() {
			ctxExt.receiveTimeoutStopped = false
			ctxExt.receiveTimeoutTimer.Reset(d)
			ctxExt.receiveTimeoutMu.Unlock()
			return
		}
	}
	ctxExt.receiveTimeoutGen++
	gen := ctxExt.receiveTimeoutGen
	ctxExt.receiveTimeoutStopped = false
	ctxExt.receiveTimeoutTimer = time.AfterFunc(d, func() {
		fn(gen)
	})
	ctxExt.receiveTimeoutMu.Unlock()
}

func (ctxExt *actorContextExtras) resetReceiveTimeoutTimer(d time.Duration, fn func(gen uint64)) {
	ctxExt.receiveTimeoutMu.Lock()
	if ctxExt.receiveTimeoutTimer != nil && ctxExt.receiveTimeoutStopped {
		// Common path: timer was cleanly stopped before message processing; reuse it with 0 allocations.
		ctxExt.receiveTimeoutStopped = false
		ctxExt.receiveTimeoutTimer.Reset(d)
	} else if ctxExt.receiveTimeoutTimer != nil {
		// Timer was armed during message processing; reuse it if it has not fired yet.
		if ctxExt.receiveTimeoutTimer.Stop() {
			ctxExt.receiveTimeoutTimer.Reset(d)
		} else {
			ctxExt.receiveTimeoutGen++
			gen := ctxExt.receiveTimeoutGen
			ctxExt.receiveTimeoutTimer = time.AfterFunc(d, func() {
				fn(gen)
			})
		}
	} else {
		// Previous timer fired concurrently with stopReceiveTimeoutTimer; create a fresh generation.
		ctxExt.receiveTimeoutGen++
		gen := ctxExt.receiveTimeoutGen
		ctxExt.receiveTimeoutStopped = false
		ctxExt.receiveTimeoutTimer = time.AfterFunc(d, func() {
			fn(gen)
		})
	}
	ctxExt.receiveTimeoutMu.Unlock()
}

func (ctxExt *actorContextExtras) stopReceiveTimeoutTimer() {
	ctxExt.receiveTimeoutMu.Lock()
	if ctxExt.receiveTimeoutTimer != nil {
		if ctxExt.receiveTimeoutTimer.Stop() {
			// Cleanly stopped before firing; keep timer & generation for 0-alloc Reset.
			ctxExt.receiveTimeoutStopped = true
		} else if !ctxExt.receiveTimeoutStopped {
			// Timer already fired; invalidate its generation so any in-flight tick is dropped.
			ctxExt.receiveTimeoutTimer = nil
			ctxExt.receiveTimeoutGen++
		}
	}
	ctxExt.receiveTimeoutMu.Unlock()
}

func (ctxExt *actorContextExtras) killReceiveTimeoutTimer() {
	ctxExt.receiveTimeoutMu.Lock()
	if ctxExt.receiveTimeoutTimer != nil {
		ctxExt.receiveTimeoutTimer.Stop()
		ctxExt.receiveTimeoutTimer = nil
	}
	ctxExt.receiveTimeoutStopped = false
	ctxExt.receiveTimeoutGen++
	ctxExt.receiveTimeoutMu.Unlock()
}

func (ctxExt *actorContextExtras) isReceiveTimeoutGenActive(gen uint64) bool {
	ctxExt.receiveTimeoutMu.Lock()
	active := ctxExt.receiveTimeoutTimer != nil && !ctxExt.receiveTimeoutStopped && ctxExt.receiveTimeoutGen == gen
	ctxExt.receiveTimeoutMu.Unlock()
	return active
}

func (ctxExt *actorContextExtras) consumeReceiveTimeoutGen(gen uint64) bool {
	ctxExt.receiveTimeoutMu.Lock()
	defer ctxExt.receiveTimeoutMu.Unlock()
	if ctxExt.receiveTimeoutTimer == nil || ctxExt.receiveTimeoutStopped || ctxExt.receiveTimeoutGen != gen {
		return false
	}
	ctxExt.receiveTimeoutTimer.Stop()
	ctxExt.receiveTimeoutTimer = nil
	ctxExt.receiveTimeoutStopped = false
	ctxExt.receiveTimeoutGen++
	return true
}

func (ctxExt *actorContextExtras) addChild(pid *PID) {
	ctxExt.children.Add(pid)
}

func (ctxExt *actorContextExtras) removeChild(pid *PID) {
	ctxExt.children.Remove(pid)
}

func (ctxExt *actorContextExtras) watch(watcher *PID) {
	ctxExt.watchers.Add(watcher)
}

func (ctxExt *actorContextExtras) unwatch(watcher *PID) {
	ctxExt.watchers.Remove(watcher)
}

type actorContext struct {
	actor             Actor
	actorClosed       bool              // mailbox-owned; marked before invoking user cleanup
	incarnation       *actorIncarnation // mailbox-owned lifetime and continuation identity
	actorSystem       *ActorSystem
	extras            *actorContextExtras
	props             *Props
	parent            *PID
	self              *PID
	receiveTimeout    time.Duration
	messageOrEnvelope interface{}
	state             int32
}

var (
	_ SenderContext   = &actorContext{}
	_ ReceiverContext = &actorContext{}
	_ SpawnerContext  = &actorContext{}
	_ basePart        = &actorContext{}
	_ stopperPart     = &actorContext{}
)

func newActorContext(actorSystem *ActorSystem, props *Props, parent *PID) *actorContext {
	ctx := &actorContext{
		parent:      parent,
		props:       props,
		actorSystem: actorSystem,
	}

	ctx.incarnateActor()

	return ctx
}

func (ctx *actorContext) ensureExtras() *actorContextExtras {
	if ctx.extras == nil {
		decorated := Context(ctx)
		if ctx.props != nil && ctx.props.contextDecoratorChain != nil {
			decorated = ctx.props.contextDecoratorChain(decorated)
		}

		ctx.extras = newActorContextExtras(decorated)
	}

	return ctx.extras
}

//
// Interface: Context
//

func (ctx *actorContext) ActorSystem() *ActorSystem {
	return ctx.actorSystem
}

func (ctx *actorContext) Logger() *slog.Logger {
	return ctx.actorSystem.Logger()
}

func (ctx *actorContext) Parent() *PID {
	return ctx.parent
}

func (ctx *actorContext) Self() *PID {
	return ctx.self
}

func (ctx *actorContext) Sender() *PID {
	return UnwrapEnvelopeSender(ctx.messageOrEnvelope)
}

func (ctx *actorContext) Actor() Actor {
	return ctx.actor
}

func (ctx *actorContext) ReceiveTimeout() time.Duration {
	return ctx.receiveTimeout
}

func (ctx *actorContext) Children() []*PID {
	if ctx.extras == nil {
		return make([]*PID, 0)
	}

	return ctx.extras.children.Values()
}

func (ctx *actorContext) Respond(response interface{}) {
	// If the message is addressed to nil forward it to the dead letter channel
	if ctx.Sender() == nil {
		ctx.actorSystem.DeadLetter.SendUserMessage(nil, response)

		return
	}

	ctx.Send(ctx.Sender(), response)
}

// Stash retains the current message, including its sender and headers, for restart replay.
func (ctx *actorContext) Stash() {
	extra := ctx.ensureExtras()
	if extra.stash == nil {
		extra.stash = linkedliststack.New()
	}

	extra.stash.Push(ctx.messageOrEnvelope)
}

func (ctx *actorContext) Watch(who *PID) {
	who.sendSystemMessage(ctx.actorSystem, &Watch{
		Watcher: ctx.self,
	})
}

func (ctx *actorContext) Unwatch(who *PID) {
	who.sendSystemMessage(ctx.actorSystem, &Unwatch{
		Watcher: ctx.self,
	})
}

func (ctx *actorContext) SetReceiveTimeout(d time.Duration) {
	if d < time.Millisecond {
		// anything less than 1 millisecond is set to zero
		d = 0
	}

	if d == ctx.receiveTimeout {
		return
	}

	ctx.receiveTimeout = d

	ctx.ensureExtras()
	if d == 0 {
		ctx.extras.killReceiveTimeoutTimer()
		return
	}
	ctx.extras.armReceiveTimeoutTimer(d, ctx.receiveTimeoutHandler)
}

func (ctx *actorContext) CancelReceiveTimeout() {
	if ctx.extras == nil {
		ctx.receiveTimeout = 0
		return
	}

	ctx.extras.killReceiveTimeoutTimer()
	ctx.receiveTimeout = 0
}

func (ctx *actorContext) receiveTimeoutHandler(gen uint64) {
	if atomic.LoadInt32(&ctx.state) >= stateStopping {
		return
	}
	if ctx.extras != nil && ctx.extras.isReceiveTimeoutGenActive(gen) {
		// Deliver generation-tagged tick directly to self without invoking actorContext.Send
		// or mutating actorContext fields from the timer goroutine.
		ctx.self.sendUserMessage(ctx.actorSystem, receiveTimeoutTriggered{gen: gen})
	}
}

func (ctx *actorContext) Forward(pid *PID) {
	if msg, ok := ctx.messageOrEnvelope.(SystemMessage); ok {
		// SystemMessage cannot be forwarded
		ctx.Logger().Error("SystemMessage cannot be forwarded", slog.Any("message", msg))

		return
	}

	ctx.sendUserMessage(pid, ctx.messageOrEnvelope)
}

// ReenterAfter queues cont on the mailbox when f completes, restoring the
// message, sender and headers from the registering turn. The callback is
// discarded if its actor instance has begun stopping or restarting.
func (ctx *actorContext) ReenterAfter(f Future, cont func(res interface{}, err error)) {
	concrete := f.(*future)
	message := ctx.messageOrEnvelope
	incarnation := ctx.incarnation
	self, actorSystem := ctx.self, ctx.actorSystem
	// Capture ownership on the actor's turn; future completion may run concurrently.
	concrete.continueWith(func(res interface{}, err error) {
		self.sendSystemMessage(actorSystem, &continuation{
			f: func() {
				cont(res, err)
			},
			message:     message,
			incarnation: incarnation,
		})
	})
}

func (ctx *actorContext) Capture() *CapturedContext {
	return &CapturedContext{
		MessageEnvelope: WrapEnvelope(ctx.messageOrEnvelope),
		Context:         ctx,
	}
}

func (ctx *actorContext) Apply(captured *CapturedContext) {
	ctx.messageOrEnvelope = captured.MessageEnvelope
}

//
// Interface: sender
//

func (ctx *actorContext) Message() interface{} {
	return UnwrapEnvelopeMessage(ctx.messageOrEnvelope)
}

func (ctx *actorContext) MessageHeader() ReadonlyMessageHeader {
	return UnwrapEnvelopeHeader(ctx.messageOrEnvelope)
}

func (ctx *actorContext) Send(pid *PID, message interface{}) {
	ctx.sendUserMessage(pid, message)
}

func (ctx *actorContext) sendUserMessage(pid *PID, message interface{}) {
	if ctx.props.senderMiddlewareChain != nil {
		ctx.props.senderMiddlewareChain(ctx.ensureExtras().context, pid, WrapEnvelope(message))
	} else {
		pid.sendUserMessage(ctx.actorSystem, message)
	}
}

// Request preserves an enveloped payload and copies its headers, replacing its
// sender with this actor so replies return here without mutating the input.
func (ctx *actorContext) Request(pid *PID, message interface{}) {
	ctx.sendUserMessage(pid, requestEnvelope(message, ctx.Self()))
}

// RequestWithCustomSender preserves an enveloped payload and copies its headers,
// replacing its sender with the provided PID (including nil) without mutating it.
func (ctx *actorContext) RequestWithCustomSender(pid *PID, message interface{}, sender *PID) {
	ctx.sendUserMessage(pid, requestEnvelope(message, sender))
}

func (ctx *actorContext) RequestFuture(pid *PID, message interface{}, timeout time.Duration) Future {
	future := NewFuture(ctx.actorSystem, timeout)
	envelope := requestEnvelope(message, future.PID())
	ctx.sendUserMessage(pid, envelope)

	return future
}

//
// Interface: receiver
//

func (ctx *actorContext) Receive(envelope *MessageEnvelope) {
	ctx.messageOrEnvelope = envelope
	ctx.defaultReceive()
	ctx.messageOrEnvelope = nil
}

func (ctx *actorContext) defaultReceive() {
	switch msg := ctx.Message().(type) {
	case *PoisonPill:
		ctx.Stop(ctx.self)

	case AutoRespond:
		if ctx.props.contextDecoratorChain != nil {
			ctx.actor.Receive(ctx.ensureExtras().context)
		} else {
			ctx.actor.Receive(ctx)
		}

		res := msg.GetAutoResponse(ctx)
		ctx.Respond(res)

	default:
		// are we using decorators, if so, ensure it has been created
		if ctx.props.contextDecoratorChain != nil {
			ctx.actor.Receive(ctx.ensureExtras().context)

			return
		}

		ctx.actor.Receive(ctx)
	}
}

//
// Interface: spawner
//

func (ctx *actorContext) Spawn(props *Props) *PID {
	pid, err := ctx.SpawnNamed(props, ctx.actorSystem.ProcessRegistry.NextID())
	if err != nil {
		panic(err)
	}

	return pid
}

func (ctx *actorContext) SpawnPrefix(props *Props, prefix string) *PID {
	pid, err := ctx.SpawnNamed(props, prefix+ctx.actorSystem.ProcessRegistry.NextID())
	if err != nil {
		panic(err)
	}

	return pid
}

func (ctx *actorContext) SpawnNamed(props *Props, name string) (*PID, error) {
	if props.guardianStrategy != nil {
		panic(errors.New("props used to spawn child cannot have GuardianStrategy"))
	}

	var pid *PID

	var err error

	if ctx.props.spawnMiddlewareChain != nil {
		pid, err = ctx.props.spawnMiddlewareChain(ctx.actorSystem, ctx.self.Id+"/"+name, props, ctx)
	} else {
		pid, err = props.spawn(ctx.actorSystem, ctx.self.Id+"/"+name, ctx)
	}

	if err != nil {
		return pid, err
	}

	ctx.ensureExtras().addChild(pid)

	return pid, nil
}

//
// Interface: stopper
//

// Stop will stop actor immediately regardless of existing user messages in mailbox.
func (ctx *actorContext) Stop(pid *PID) {
	if ctx.actorSystem.Config.MetricsEnabled {
		metricsSystem, ok := ctx.actorSystem.Extensions.Get(extensionID).(*Metrics)
		if ok && metricsSystem.Enabled() {
			metricsContext := context.Background()
			if instruments := metricsSystem.metrics.Get(metrics.InternalActorMetrics); instruments != nil {
				instruments.ActorStoppedCount.Add(metricsContext, 1, metric.WithAttributes(metricsSystem.CommonLabels(ctx)...))
			}
		}
	}

	pid.ref(ctx.actorSystem).Stop(pid)
}

// StopFuture will stop actor immediately regardless of existing user messages in mailbox, and return its future.
func (ctx *actorContext) StopFuture(pid *PID) Future {
	future := newFuture(ctx.actorSystem, 10*time.Second)

	pid.sendSystemMessage(ctx.actorSystem, &Watch{Watcher: future.pid})
	ctx.Stop(pid)

	return future
}

// Poison will tell actor to stop after processing current user messages in mailbox.
func (ctx *actorContext) Poison(pid *PID) {
	pid.sendUserMessage(ctx.actorSystem, poisonPillMessage)
}

// PoisonFuture will tell actor to stop after processing current user messages in mailbox, and return its future.
func (ctx *actorContext) PoisonFuture(pid *PID) Future {
	future := newFuture(ctx.actorSystem, 10*time.Second)

	pid.sendSystemMessage(ctx.actorSystem, &Watch{Watcher: future.pid})
	ctx.Poison(pid)

	return future
}

//
// Interface: MessageInvoker
//

func (ctx *actorContext) InvokeUserMessage(md interface{}) {
	if atomic.LoadInt32(&ctx.state) == stateStopped {
		// already stopped
		return
	}

	if tick, ok := md.(receiveTimeoutTriggered); ok {
		if ctx.extras == nil || !ctx.extras.consumeReceiveTimeoutGen(tick.gen) {
			return
		}
		ctx.receiveTimeout = 0
		md = receiveTimeoutMessage
	}

	influenceTimeout := true
	if ctx.receiveTimeout > 0 {
		// Classify the payload while preserving the original envelope for dispatch.
		_, influenceTimeout = UnwrapEnvelopeMessage(md).(NotInfluenceReceiveTimeout)
		influenceTimeout = !influenceTimeout

		if influenceTimeout {
			ctx.extras.stopReceiveTimeoutTimer()
		}
	}

	systemMetrics, ok := ctx.actorSystem.Extensions.Get(extensionID).(*Metrics)
	if ok && ctx.actorSystem.Config.MetricsEnabled && systemMetrics.Enabled() {
		metricsContext := context.Background()
		instruments := systemMetrics.metrics.Get(metrics.InternalActorMetrics)
		if instruments != nil {
			if ap, ok := ctx.self.ref(ctx.actorSystem).(*ActorProcess); ok {
				instruments.ActorMailboxLength.Record(metricsContext, int64(ap.mailbox.UserMessageCount()), metric.WithAttributes(systemMetrics.CommonLabels(ctx)...))
			}

			t := time.Now()
			ctx.processMessage(md)
			delta := time.Since(t)

			labels := append(
				systemMetrics.CommonLabels(ctx),
				attribute.String("messagetype", MessageName(md)),
			)
			instruments.ActorMessageReceiveDuration.Record(metricsContext, delta.Seconds(), metric.WithAttributes(labels...))
		} else {
			ctx.processMessage(md)
		}
	} else {
		ctx.processMessage(md)
	}

	if ctx.receiveTimeout > 0 && influenceTimeout {
		ctx.extras.resetReceiveTimeoutTimer(ctx.receiveTimeout, ctx.receiveTimeoutHandler)
	}
}

func (ctx *actorContext) processMessage(m interface{}) {
	if ctx.props.receiverMiddlewareChain != nil {
		ctx.props.receiverMiddlewareChain(ctx.ensureExtras().context, WrapEnvelope(m))

		return
	}

	if ctx.props.contextDecoratorChain != nil {
		ctx.ensureExtras().context.Receive(WrapEnvelope(m))

		return
	}

	ctx.messageOrEnvelope = m
	ctx.defaultReceive()
	ctx.messageOrEnvelope = nil // release message
}

func (ctx *actorContext) incarnateActor() {
	ctx.incarnation = newActorIncarnation()
	atomic.StoreInt32(&ctx.state, stateAlive)
	ctx.actor = ctx.props.producer(ctx.actorSystem)
	ctx.actorClosed = false

	if ctx.actorSystem.Config.MetricsEnabled {
		metricsSystem, ok := ctx.actorSystem.Extensions.Get(extensionID).(*Metrics)
		if ok && metricsSystem.Enabled() {
			metricsContext := context.Background()
			if instruments := metricsSystem.metrics.Get(metrics.InternalActorMetrics); instruments != nil {
				instruments.ActorSpawnCount.Add(metricsContext, 1, metric.WithAttributes(metricsSystem.CommonLabels(ctx)...))
			}
		}
	}
}

// InvokeSystemMessage dispatches lifecycle messages and continuations belonging
// to the current live actor instance.
func (ctx *actorContext) InvokeSystemMessage(message interface{}) {
	//goland:noinspection GrazieInspection
	switch msg := message.(type) {
	case *continuation:
		// Check at dispatch: a valid completion can be queued behind a restart.
		if atomic.LoadInt32(&ctx.state) != stateAlive || msg.incarnation != ctx.incarnation {
			return
		}
		ctx.messageOrEnvelope = msg.message // apply the message that was present when we started the await
		msg.f()                             // invoke the continuation in the current actor context

		ctx.messageOrEnvelope = nil // release the message
	case *Started:
		ctx.InvokeUserMessage(msg) // forward
	case *Watch:
		ctx.handleWatch(msg)
	case *Unwatch:
		ctx.handleUnwatch(msg)
	case *Stop:
		ctx.handleStop()
	case *Terminated:
		ctx.handleTerminated(msg)
	case *Failure:
		ctx.handleFailure(msg)
	case *Restart:
		ctx.handleRestart()
	default:
		ctx.Logger().Error("unknown system message", slog.Any("message", msg))
	}
}

func (ctx *actorContext) handleRootFailure(failure *Failure) {
	defaultSupervisionStrategy.HandleFailure(ctx.actorSystem, ctx, failure.Who, failure.RestartStats, failure.Reason, failure.Message)
}

func (ctx *actorContext) handleWatch(msg *Watch) {
	if atomic.LoadInt32(&ctx.state) >= stateStopping {
		msg.Watcher.sendSystemMessage(ctx.actorSystem, &Terminated{
			Who: ctx.self,
		})
	} else {
		ctx.ensureExtras().watch(msg.Watcher)
	}
}

func (ctx *actorContext) handleUnwatch(msg *Unwatch) {
	if ctx.extras == nil {
		return
	}

	ctx.extras.unwatch(msg.Watcher)
}

func (ctx *actorContext) handleRestart() {
	if atomic.LoadInt32(&ctx.state) >= stateStopping {
		return
	}
	atomic.StoreInt32(&ctx.state, stateRestarting)
	ctx.cancelLifetime()
	ctx.InvokeUserMessage(restartingMessage)
	ctx.stopAllChildren()
	ctx.tryRestartOrTerminate()

	if ctx.actorSystem.Config.MetricsEnabled {
		metricsSystem, ok := ctx.actorSystem.Extensions.Get(extensionID).(*Metrics)
		if ok && metricsSystem.Enabled() {
			metricsContext := context.Background()
			if instruments := metricsSystem.metrics.Get(metrics.InternalActorMetrics); instruments != nil {
				instruments.ActorRestartedCount.Add(metricsContext, 1, metric.WithAttributes(metricsSystem.CommonLabels(ctx)...))
			}
		}
	}
}

// I am stopping.
func (ctx *actorContext) handleStop() {
	if atomic.LoadInt32(&ctx.state) >= stateStopping {
		// already stopping or stopped
		return
	}

	atomic.StoreInt32(&ctx.state, stateStopping)
	ctx.cancelLifetime()

	ctx.InvokeUserMessage(stoppingMessage)
	ctx.stopAllChildren()
	ctx.tryRestartOrTerminate()
}

// child stopped, check if we can stop or restart (if needed).
func (ctx *actorContext) handleTerminated(msg *Terminated) {
	if ctx.extras != nil {
		ctx.extras.removeChild(msg.Who)
	}

	ctx.InvokeUserMessage(msg)
	ctx.tryRestartOrTerminate()
}

// offload the supervision completely to the supervisor strategy.
func (ctx *actorContext) handleFailure(msg *Failure) {
	if strategy, ok := ctx.actor.(SupervisorStrategy); ok {
		strategy.HandleFailure(ctx.actorSystem, ctx, msg.Who, msg.RestartStats, msg.Reason, msg.Message)

		return
	}

	ctx.props.getSupervisor().HandleFailure(ctx.actorSystem, ctx, msg.Who, msg.RestartStats, msg.Reason, msg.Message)
}

func (ctx *actorContext) stopAllChildren() {
	if ctx.extras == nil {
		return
	}

	pids := ctx.extras.children.pids
	for i := len(pids) - 1; i >= 0; i-- {
		pids[i].sendSystemMessage(ctx.actorSystem, stopMessage)
	}
}

func (ctx *actorContext) tryRestartOrTerminate() {
	if ctx.extras != nil && !ctx.extras.children.Empty() {
		return
	}

	switch atomic.LoadInt32(&ctx.state) {
	case stateRestarting:
		ctx.CancelReceiveTimeout()
		ctx.restart()
	case stateStopping:
		ctx.CancelReceiveTimeout()
		ctx.finalizeStop()
	}
}

func (ctx *actorContext) restart() {
	if err := ctx.closeActor(); err != nil {
		ctx.Logger().Error("Actor cleanup failed; stopping instead of restarting", slog.Any("child", ctx.self), slog.Any("reason", err))
		atomic.StoreInt32(&ctx.state, stateStopping)
		ctx.finalizeStop()
		return
	}
	ctx.incarnateActor()
	ctx.self.sendSystemMessage(ctx.actorSystem, resumeMailboxMessage)
	ctx.InvokeUserMessage(startedMessage)

	if ctx.extras != nil && ctx.extras.stash != nil {
		for !ctx.extras.stash.Empty() {
			msg, _ := ctx.extras.stash.Pop()
			ctx.InvokeUserMessage(msg)
		}
	}
}

func (ctx *actorContext) finalizeStop() {
	ctx.actorSystem.ProcessRegistry.Remove(ctx.self)
	func() {
		defer func() {
			if err := ctx.closeActor(); err != nil {
				ctx.Logger().Error("Actor cleanup failed during stop", slog.Any("child", ctx.self), slog.Any("reason", err))
			}
			if ctx.extras != nil {
				ctx.extras.extensions.Finalize()
			}
		}()
		ctx.InvokeUserMessage(stoppedMessage)
	}()

	otherStopped := &Terminated{Who: ctx.self}
	// Notify watchers
	if ctx.extras != nil {
		ctx.extras.watchers.ForEach(func(_ int, pid *PID) {
			pid.sendSystemMessage(ctx.actorSystem, otherStopped)
		})
	}
	// Notify parent
	if ctx.parent != nil {
		ctx.parent.sendSystemMessage(ctx.actorSystem, otherStopped)
	}

	atomic.StoreInt32(&ctx.state, stateStopped)
}

// closeActor releases an incarnation once, even if Close fails or panics, or
// replacement production fails and supervision re-enters the restart path.
func (ctx *actorContext) closeActor() (err error) {
	if ctx.actorClosed {
		return nil
	}
	ctx.actorClosed = true
	defer func() {
		if reason := recover(); reason != nil {
			err = fmt.Errorf("actor Close panicked: %v", reason)
		}
	}()
	if closer, ok := ctx.actor.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

//
// Interface: Supervisor
//

func (ctx *actorContext) EscalateFailure(reason interface{}, message interface{}) {
	ctx.Logger().Info("[ACTOR] Recovering", slog.Any("self", ctx.self), slog.Any("reason", reason))
	// debug setting, allows to output supervision failures in console/error level
	if ctx.actorSystem.Config.DeveloperSupervisionLogging {
		fmt.Printf("debug.Stack(): %s\n", debug.Stack())
		fmt.Println("[Supervision] Actor:", ctx.self, " failed with message:", message, " exception:", reason)
		ctx.Logger().Error("[Supervision]", slog.Any("actor", ctx.self), slog.Any("message", message), slog.Any("exception", reason))
	}

	if ctx.actorSystem.Config.MetricsEnabled {
		metricsSystem, ok := ctx.actorSystem.Extensions.Get(extensionID).(*Metrics)
		if ok && metricsSystem.Enabled() {
			metricsContext := context.Background()
			if instruments := metricsSystem.metrics.Get(metrics.InternalActorMetrics); instruments != nil {
				instruments.ActorFailureCount.Add(metricsContext, 1, metric.WithAttributes(metricsSystem.CommonLabels(ctx)...))
			}
		}
	}

	failure := &Failure{Reason: reason, Who: ctx.self, RestartStats: ctx.ensureExtras().restartStats(), Message: message}

	ctx.self.sendSystemMessage(ctx.actorSystem, suspendMailboxMessage)

	if ctx.parent == nil {
		ctx.handleRootFailure(failure)
	} else {
		ctx.parent.sendSystemMessage(ctx.actorSystem, failure)
	}
}

// RestartChildren delivers the original reason in each child's Restart message.
func (ctx *actorContext) RestartChildren(reason interface{}, pids ...*PID) {
	for _, pid := range pids {
		pid.sendSystemMessage(ctx.actorSystem, &Restart{Reason: reason})
	}
}

func (ctx *actorContext) StopChildren(pids ...*PID) {
	for _, pid := range pids {
		pid.sendSystemMessage(ctx.actorSystem, stopMessage)
	}
}

func (ctx *actorContext) ResumeChildren(pids ...*PID) {
	for _, pid := range pids {
		pid.sendSystemMessage(ctx.actorSystem, resumeMailboxMessage)
	}
}

//
// Miscellaneous
//

func (ctx *actorContext) GoString() string {
	return ctx.self.String()
}

func (ctx *actorContext) String() string {
	return ctx.self.String()
}

func (ctx *actorContext) Get(id ctxext.ContextExtensionID) ctxext.ContextExtension {
	if id == lifetimeContextExtensionID {
		return ctx.incarnation
	}

	extras := ctx.ensureExtras()
	ext := extras.extensions.Get(id)

	return ext
}

func (ctx *actorContext) Set(ext ctxext.ContextExtension) {
	extras := ctx.ensureExtras()
	extras.extensions.Set(ext)
}
