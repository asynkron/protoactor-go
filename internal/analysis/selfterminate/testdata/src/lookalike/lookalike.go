package lookalike

import pa "github.com/asynkron/protoactor-go/actor"

// PID is unrelated to Proto.Actor's PID.
type PID struct{}

// Future is unrelated to Proto.Actor's Future.
type Future struct{}

// Wait only resembles the library's blocking method.
func (Future) Wait() error { return nil }

// Result only resembles the library's blocking method.
func (Future) Result() (any, error) { return nil, nil }

// Context is unrelated to Proto.Actor's Context.
type Context struct{}

// Self returns an unrelated PID.
func (Context) Self() *PID { return nil }

// StopFuture returns an unrelated future.
func (Context) StopFuture(*PID) Future { return Future{} }

// PoisonFuture returns an unrelated future.
func (Context) PoisonFuture(*PID) Future { return Future{} }

type actor struct{}

func (actor) Receive(ctx Context) {
	_ = ctx.StopFuture(ctx.Self()).Wait()
	_, _ = ctx.PoisonFuture(ctx.Self()).Result()
	future := ctx.StopFuture(ctx.Self())
	_ = future.Wait()
}

type realActor struct{}

func (realActor) Receive(ctx pa.Context) {
	var unrelated Context
	_ = unrelated.StopFuture(unrelated.Self()).Wait()
	_, _ = unrelated.PoisonFuture(unrelated.Self()).Result()
	future := unrelated.StopFuture(unrelated.Self())
	_ = future.Wait()
	_ = ctx
}
