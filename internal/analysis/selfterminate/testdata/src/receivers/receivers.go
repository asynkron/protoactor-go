package receivers

import pa "github.com/asynkron/protoactor-go/actor"

type direct struct{}

func (*direct) Receive(ctx pa.Context) {
	switch ctx.Message() {
	case "stop wait":
		_ = ctx.StopFuture(ctx.Self()).Wait() // want "Receive synchronously calls Wait on StopFuture.*use Stop"
	case "stop result":
		_, _ = ctx.StopFuture(ctx.Self()).Result() // want "Receive synchronously calls Result on StopFuture.*use Stop"
	case "poison wait":
		_ = ctx.PoisonFuture(ctx.Self()).Wait() // want "Receive synchronously calls Wait on PoisonFuture.*use Poison"
	case "poison result":
		_, _ = (ctx.PoisonFuture((ctx).Self())).Result() // want "Receive synchronously calls Result on PoisonFuture.*use Poison"
	}
}

type locals struct{}

func (locals) Receive(ctx pa.Context) {
	switch ctx.Message() {
	case "stop wait":
		future := ctx.StopFuture(ctx.Self())
		_ = future.Wait() // want "Receive synchronously calls Wait on StopFuture.*use Stop"
	case "stop result":
		var future pa.Future = ctx.StopFuture(ctx.Self())
		_, _ = future.Result() // want "Receive synchronously calls Result on StopFuture.*use Stop"
	case "poison wait":
		var future = ctx.PoisonFuture(ctx.Self())
		_ = future.Wait() // want "Receive synchronously calls Wait on PoisonFuture.*use Poison"
	case "poison result":
		var future pa.Future
		future = ctx.PoisonFuture(ctx.Self())
		_, _ = future.Result() // want "Receive synchronously calls Result on PoisonFuture.*use Poison"
	}
}

type contextAlias = pa.Context
type aliased struct{}

func (aliased) Receive(turn contextAlias) {
	future := (turn).StopFuture(turn.Self())
	{
		_ = (future).Wait() // want "Receive synchronously calls Wait on StopFuture"
	}
}

type deferred struct{}

func (deferred) Receive(ctx pa.Context) {
	defer ctx.StopFuture(ctx.Self()).Wait() // want "Receive synchronously calls Wait on StopFuture"
}

func consume(error) {}

type asynchronous struct{}

func (asynchronous) Receive(ctx pa.Context) {
	go ctx.StopFuture(ctx.Self()).Wait()
	future := ctx.PoisonFuture(ctx.Self())
	go future.Result()
	go func() { _ = ctx.StopFuture(ctx.Self()).Wait() }()
	// Go call arguments still execute synchronously on the Receive turn.
	go consume(ctx.StopFuture(ctx.Self()).Wait()) // want "Receive synchronously calls Wait on StopFuture"
}

type safe struct {
	other *pa.PID
	ctx   pa.Context
}

func (a *safe) Receive(ctx pa.Context) {
	ctx.Stop(ctx.Self())
	ctx.Poison(ctx.Self())
	_ = ctx.StopFuture(ctx.Self())
	future := ctx.PoisonFuture(ctx.Self())
	_ = future
	_ = ctx.StopFuture(a.other).Wait()
	_, _ = ctx.PoisonFuture(a.other).Result()
	otherFuture := ctx.PoisonFuture(a.other)
	_ = otherFuture.Wait()
	_ = ctx.StopFuture(a.ctx.Self()).Wait()
	// A different context's self is not proven to be this actor.
	_ = a.ctx.StopFuture(a.ctx.Self()).Wait()
}

// A method with another name and a free function named Receive are out of scope.
func (*safe) Cleanup(ctx pa.Context) {
	_ = ctx.StopFuture(ctx.Self()).Wait()
	_, _ = ctx.PoisonFuture(ctx.Self()).Result()
}

func Receive(ctx pa.Context) {
	future := ctx.StopFuture(ctx.Self())
	_ = future.Wait()
}

type wrongSignature struct{}

func (wrongSignature) Receive(ctx pa.Context) error {
	return ctx.StopFuture(ctx.Self()).Wait()
}

type shadowed struct{ external pa.Context }

func (a shadowed) Receive(ctx pa.Context) {
	{
		ctx := a.external
		_ = ctx.StopFuture(ctx.Self()).Wait()
	}
	_ = ctx.StopFuture(ctx.Self()).Wait() // want "Receive synchronously calls Wait on StopFuture"
}

type reassigned struct{ other *pa.PID }

func (a reassigned) Receive(ctx pa.Context) {
	future := ctx.StopFuture(ctx.Self())
	future = ctx.StopFuture(a.other)
	_ = future.Wait()
	conditional := ctx.PoisonFuture(ctx.Self())
	if ctx.Message() != nil {
		conditional = ctx.PoisonFuture(a.other)
	}
	_, _ = conditional.Result()
	{
		future := ctx.StopFuture(a.other)
		_ = future.Wait()
	}
}

type escaped struct{ other *pa.PID }

func (a escaped) Receive(ctx pa.Context) {
	future := ctx.PoisonFuture(ctx.Self())
	address := &future
	*address = ctx.PoisonFuture(a.other)
	_ = future.Wait()
	captured := ctx.StopFuture(ctx.Self())
	func() { captured = ctx.StopFuture(a.other) }()
	_ = captured.Wait()
}

type replacedContext struct{ external pa.Context }

func (a replacedContext) Receive(ctx pa.Context) {
	ctx = a.external
	_ = ctx.StopFuture(ctx.Self()).Wait()
}

func replaceContext(*pa.Context) {}

type escapedContext struct{}

func (escapedContext) Receive(ctx pa.Context) {
	replaceContext(&ctx)
	_ = ctx.StopFuture(ctx.Self()).Wait()
}

type conditional struct{}

func (conditional) Receive(ctx pa.Context) {
	var future pa.Future
	if ctx.Message() != nil {
		future = ctx.StopFuture(ctx.Self())
	}
	_ = future.Wait()
}

var sharedFuture pa.Future

type global struct{}

func (global) Receive(ctx pa.Context) {
	sharedFuture = ctx.StopFuture(ctx.Self())
	_ = sharedFuture.Wait()
}

type gotoFlow struct{}

func (gotoFlow) Receive(ctx pa.Context) {
	var future pa.Future
	if ctx.Message() != nil {
		goto wait
	}
	future = ctx.StopFuture(ctx.Self())
wait:
	_ = future.Wait()
}

// Aliases and helper functions are deliberately outside the prototype's proof.
type indirect struct{}

func makeFuture(ctx pa.Context) pa.Future { return ctx.StopFuture(ctx.Self()) }

func (indirect) Receive(ctx pa.Context) {
	self := ctx.Self()
	_ = ctx.StopFuture(self).Wait()
	context := ctx
	_ = context.StopFuture(context.Self()).Wait()
	future := ctx.StopFuture(ctx.Self())
	alias := future
	_ = alias.Wait()
	_ = makeFuture(ctx).Wait()
}
