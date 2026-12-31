package actor

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/metrics"
	"go.opentelemetry.io/otel/metric"
)

// ErrTimeout is the error used when a future times out before receiving a result.
var ErrTimeout = errors.New("future: timeout")

// ErrDeadLetter indicates that a request could not reach its target PID.
var ErrDeadLetter = errors.New("future: dead letter")

// Future defines the public interface for future responses.
type Future interface {
	// PID to the backing actor for the Future result.
	PID() *PID
	// PipeTo forwards the result or error of the future to the specified PIDs.
	PipeTo(pids ...*PID)
	// Result waits for the future to resolve and returns the payload or error.
	// It does not wait for PipeTo recipients or completion callbacks to finish.
	// Use ResultWithEnvelope to also retrieve reply headers and sender.
	Result() (interface{}, error)
	// Wait blocks until the future resolves and returns the error, if any.
	// Like Result, it does not wait for recipient or callback processing.
	Wait() error
}

// ResultWithContext waits for a future's result or for ctx to end.
// Ending the wait does not stop the future or cancel work at the recipient.
// For a custom Future, its Result must eventually return to release the waiter.
func ResultWithContext(ctx context.Context, f Future) (any, error) {
	if ctx.Done() == nil {
		return f.Result()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	type outcome struct {
		value any
		err   error
	}
	done := make(chan outcome, 1)
	if concrete, ok := f.(*future); ok {
		concrete.continueWith(func(value any, err error) {
			done <- outcome{value: value, err: err}
		})
	} else {
		go func() {
			value, err := f.Result()
			done <- outcome{value: value, err: err}
		}()
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-done:
		return result.value, result.err
	}
}

// ResultWithEnvelope waits for f to resolve and returns its reply envelope.
// Futures created by this package preserve reply headers and sender without
// changing the payload or error returned by Future.Result. A plain reply has a
// nil Header and Sender. On error, the returned envelope is nil.
//
// The winning reply's envelope and headers are copied at completion. Each call
// returns another copy, so callers may modify the returned envelope and headers
// independently. Message and Sender retain their original references. As with
// any send, the sender must not mutate the envelope during delivery.
//
// For other Future implementations, ResultWithEnvelope wraps the value returned
// by Result, copying its envelope and headers if present. It cannot recover
// metadata already discarded by that implementation.
func ResultWithEnvelope(f Future) (*MessageEnvelope, error) {
	result, err := f.Result()
	if err != nil {
		return nil, err
	}
	if concrete, ok := f.(*future); ok {
		concrete.cond.L.Lock()
		reply := cloneFutureEnvelope(concrete.reply)
		concrete.cond.L.Unlock()
		if reply != nil {
			return reply, nil
		}
		return &MessageEnvelope{Message: result}, nil
	}
	return cloneFutureEnvelope(WrapEnvelope(result)), nil
}

func cloneFutureEnvelope(envelope *MessageEnvelope) *MessageEnvelope {
	if envelope == nil {
		return nil
	}
	clone := *envelope
	if envelope.Header != nil {
		clone.Header = envelope.Header.ToMap()
	}
	return &clone
}

type futureState uint8

const (
	futurePending futureState = iota
	futureCompleting
	futureDone
)

// newFuture creates and returns a new future with a timeout of duration d.
// A negative duration disables the timeout.
func newFuture(actorSystem *ActorSystem, d time.Duration) *future {
	ref := &futureProcess{future{actorSystem: actorSystem, cond: sync.NewCond(&sync.Mutex{})}}
	id := actorSystem.ProcessRegistry.NextID()

	pid, ok := actorSystem.ProcessRegistry.Add(ref, "future"+id)
	if !ok {
		actorSystem.Logger().Error("failed to register future process", slog.Any("pid", pid))
	}

	if actorSystem.Config.MetricsEnabled {
		sysMetrics, ok := actorSystem.Extensions.Get(extensionID).(*Metrics)
		if ok && sysMetrics.Enabled() {
			if instruments := sysMetrics.metrics.Get(metrics.InternalActorMetrics); instruments != nil {
				ctx := context.Background()
				labels := SystemLabels(ref.actorSystem)

				instruments.FuturesStartedCount.Add(ctx, 1, metric.WithAttributes(labels...))
			}
		}
	}

	ref.pid = pid

	if d >= 0 {
		ref.cond.L.Lock()
		if ref.state == futurePending {
			ref.t = time.AfterFunc(d, func() {
				ref.complete(pid, nil, nil, ErrTimeout, true)
			})
		}
		ref.cond.L.Unlock()
	}

	return &ref.future
}

// NewFuture creates and returns a new Future with a timeout of duration d.
// A negative duration disables the timeout.
func NewFuture(actorSystem *ActorSystem, d time.Duration) Future {
	return newFuture(actorSystem, d)
}

type future struct {
	actorSystem *ActorSystem
	pid         *PID
	cond        *sync.Cond
	// protected by cond
	state       futureState
	result      interface{}
	reply       *MessageEnvelope
	err         error
	t           *time.Timer
	pipes       []*PID
	completions []func(res interface{}, err error)
}

// PID to the backing actor for the Future result.
func (f *future) PID() *PID {
	return f.pid
}

// PipeTo forwards the result or error of the future to the specified pids.
func (f *future) PipeTo(pids ...*PID) {
	if len(pids) == 0 {
		return
	}

	f.cond.L.Lock()
	if f.state == futurePending {
		f.pipes = append(f.pipes, pids...)
		f.cond.L.Unlock()
		return
	}
	res, err := f.result, f.err
	f.cond.L.Unlock()

	f.sendToPipes(pids, res, err)
}

func (f *future) sendToPipes(pipes []*PID, res interface{}, err error) {
	if len(pipes) == 0 {
		return
	}

	var message interface{}
	if err != nil {
		message = err
	} else {
		message = res
	}

	for _, pid := range pipes {
		if pid != nil {
			pid.sendUserMessage(f.actorSystem, message)
		}
	}
}

// Result waits for the future to resolve, independently of recipient processing.
func (f *future) Result() (interface{}, error) {
	f.cond.L.Lock()
	for f.state != futureDone {
		f.cond.Wait()
	}
	res, err := f.result, f.err
	f.cond.L.Unlock()

	return res, err
}

// Wait blocks until the future resolves, independently of recipient processing,
// and returns the error, if any.
func (f *future) Wait() error {
	_, err := f.Result()
	return err
}

func (f *future) continueWith(continuation func(res interface{}, err error)) {
	f.cond.L.Lock()
	if f.state == futureDone {
		res, err := f.result, f.err
		f.cond.L.Unlock()
		continuation(res, err)
		return
	}
	f.completions = append(f.completions, continuation)
	f.cond.L.Unlock()
}

// futureProcess accepts replies for a future's response PID.
type futureProcess struct {
	future
}

var _ Process = &futureProcess{}

func (ref *futureProcess) SendUserMessage(pid *PID, message interface{}) {
	_, msg, _ := UnwrapEnvelope(message)

	if _, ok := msg.(*DeadLetterResponse); ok {
		ref.complete(pid, nil, nil, ErrDeadLetter, true)
		return
	}
	reply, _ := message.(*MessageEnvelope)
	ref.complete(pid, msg, reply, nil, true)
}

func (ref *futureProcess) SendSystemMessage(pid *PID, message interface{}) {
	ref.complete(pid, message, nil, nil, true)
}

func (ref *futureProcess) complete(pid *PID, res interface{}, reply *MessageEnvelope, err error, recordMetrics bool) {
	ref.cond.L.Lock()
	if ref.state != futurePending {
		ref.cond.L.Unlock()
		return
	}

	ref.result = res
	ref.reply = cloneFutureEnvelope(reply)
	ref.err = err
	ref.state = futureCompleting

	timer := ref.t
	ref.t = nil
	pipes := ref.pipes
	ref.pipes = nil

	if timer != nil {
		timer.Stop()
	}

	ref.actorSystem.ProcessRegistry.Remove(pid)
	ref.cond.L.Unlock()

	// Keep completion metrics visible to Result()/Wait() callers.
	if recordMetrics {
		ref.instrument(err)
	}

	ref.cond.L.Lock()
	completions := ref.completions
	ref.completions = nil
	ref.state = futureDone
	ref.cond.Broadcast()
	ref.cond.L.Unlock()

	// Publish before external sends: a synchronous recipient can read this future.
	// Recipient and callback code must run without holding cond.L.
	ref.sendToPipes(pipes, res, err)
	ref.runCompletions(completions, res, err)
}

func (ref *futureProcess) instrument(err error) {
	if ref.actorSystem.Config.MetricsEnabled {
		sysMetrics, ok := ref.actorSystem.Extensions.Get(extensionID).(*Metrics)
		if ok && sysMetrics.Enabled() {
			ctx := context.Background()
			labels := SystemLabels(ref.actorSystem)

			instruments := sysMetrics.metrics.Get(metrics.InternalActorMetrics)
			if instruments != nil {
				switch err {
				case nil:
					// The future completed successfully.
					instruments.FuturesCompletedCount.Add(ctx, 1, metric.WithAttributes(labels...))
				case ErrTimeout:
					// Only count actual timeouts as timed out futures.
					instruments.FuturesTimedOutCount.Add(ctx, 1, metric.WithAttributes(labels...))
					// Other errors are not counted toward timeout metrics.
				}
			}
		}
	}
}

func (ref *futureProcess) Stop(pid *PID) {
	ref.cond.L.Lock()
	if ref.state != futurePending {
		ref.cond.L.Unlock()
		return
	}
	res, err := ref.result, ref.err
	ref.cond.L.Unlock()

	ref.complete(pid, res, nil, err, false)
}

func (f *future) runCompletions(completions []func(res interface{}, err error), res interface{}, err error) {
	for _, completion := range completions {
		completion(res, err)
	}
}
