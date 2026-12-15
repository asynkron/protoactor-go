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

// ErrDeadLetter is meaning you request to a unreachable PID.
var ErrDeadLetter = errors.New("future: dead letter")

// Future defines the public interface for future responses.
type Future interface {
	// PID to the backing actor for the Future result.
	PID() *PID
	// PipeTo forwards the result or error of the future to the specified PIDs.
	PipeTo(pids ...*PID)
	// Result waits for the future to resolve and returns the result or error.
	Result() (interface{}, error)
	// Wait blocks until the future resolves and returns the error, if any.
	Wait() error
}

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
		if !ref.done {
			ref.t = time.AfterFunc(d, func() {
				ref.complete(pid, nil, ErrTimeout)
			})
		}
		ref.cond.L.Unlock()
	}

	return &ref.future
}

// NewFuture creates and returns a new Future with a timeout of duration d.
func NewFuture(actorSystem *ActorSystem, d time.Duration) Future {
	return newFuture(actorSystem, d)
}

type future struct {
	actorSystem *ActorSystem
	pid         *PID
	cond        *sync.Cond
	// protected by cond
	done        bool
	result      interface{}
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
	f.cond.L.Lock()
	f.pipes = append(f.pipes, pids...)
	var toSend []*PID
	var res interface{}
	var err error
	// for an already completed future, force push the result to targets.
	if f.done {
		toSend = f.pipes
		f.pipes = nil
		res = f.result
		err = f.err
	}
	f.cond.L.Unlock()

	f.sendToPipes(toSend, res, err)
}

func (f *future) sendToPipes(pipes []*PID, res interface{}, err error) {
	if len(pipes) == 0 {
		return
	}

	var m interface{}
	if err != nil {
		m = err
	} else {
		m = res
	}

	for _, pid := range pipes {
		if pid != nil {
			pid.sendUserMessage(f.actorSystem, m)
		}
	}
}

// Result waits for the future to resolve.
func (f *future) Result() (interface{}, error) {
	f.cond.L.Lock()
	for !f.done {
		f.cond.Wait()
	}
	res, err := f.result, f.err
	f.cond.L.Unlock()

	return res, err
}

// Wait blocks until the future resolves and returns the error, if any.
func (f *future) Wait() error {
	_, err := f.Result()
	return err
}

func (f *future) continueWith(continuation func(res interface{}, err error)) {
	f.cond.L.Lock()
	if f.done {
		res, err := f.result, f.err
		f.cond.L.Unlock()
		continuation(res, err)
		return
	}
	f.completions = append(f.completions, continuation)
	f.cond.L.Unlock()
}

// futureProcess is a struct carrying a response PID and a channel where the response is placed.
type futureProcess struct {
	future
}

var _ Process = &futureProcess{}

func (ref *futureProcess) SendUserMessage(pid *PID, message interface{}) {
	_, msg, _ := UnwrapEnvelope(message)

	if _, ok := msg.(*DeadLetterResponse); ok {
		ref.complete(pid, nil, ErrDeadLetter)
		return
	}
	ref.complete(pid, msg, nil)
}

func (ref *futureProcess) SendSystemMessage(pid *PID, message interface{}) {
	ref.complete(pid, message, nil)
}

func (ref *futureProcess) complete(pid *PID, res interface{}, err error) {
	ref.cond.L.Lock()
	if ref.done {
		ref.cond.L.Unlock()
		return
	}

	ref.result = res
	ref.err = err
	ref.done = true

	tp := ref.t
	ref.t = nil
	pipes := ref.pipes
	ref.pipes = nil
	completions := ref.completions
	ref.completions = nil

	if tp != nil {
		tp.Stop()
	}

	ref.actorSystem.ProcessRegistry.Remove(pid)
	ref.cond.Broadcast()
	ref.cond.L.Unlock()

	ref.instrument(err)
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
	if ref.done {
		ref.cond.L.Unlock()
		return
	}

	ref.done = true
	res, err := ref.result, ref.err
	tp := ref.t
	ref.t = nil
	pipes := ref.pipes
	ref.pipes = nil
	completions := ref.completions
	ref.completions = nil

	if tp != nil {
		tp.Stop()
	}

	ref.actorSystem.ProcessRegistry.Remove(pid)
	ref.cond.Broadcast()
	ref.cond.L.Unlock()

	ref.sendToPipes(pipes, res, err)
	ref.runCompletions(completions, res, err)
}

func (f *future) runCompletions(completions []func(res interface{}, err error), res interface{}, err error) {
	for _, c := range completions {
		c(res, err)
	}
}
