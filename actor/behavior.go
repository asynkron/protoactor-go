package actor

import (
	"log/slog"
)

// Behavior dispatches messages to the top of a stack of receive functions.
// Its zero value is an empty stack ready for use.
type Behavior []ReceiveFunc

// NewBehavior returns an empty behavior stack.
func NewBehavior() Behavior {
	return make(Behavior, 0)
}

// Become replaces the entire stack with receive.
func (b *Behavior) Become(receive ReceiveFunc) {
	b.clear()
	b.push(receive)
}

// BecomeStacked pushes receive, preserving the previous handlers underneath it.
func (b *Behavior) BecomeStacked(receive ReceiveFunc) {
	b.push(receive)
}

// UnbecomeStacked removes the top handler. An empty stack is unchanged.
func (b *Behavior) UnbecomeStacked() {
	b.pop()
}

// Receive invokes the top handler, or logs an error if the stack is empty.
func (b *Behavior) Receive(context Context) {
	behavior, ok := b.peek()
	if ok {
		behavior(context)
	} else {
		context.Logger().Error("empty behavior called", slog.Any("pid", context.Self()))
	}
}

func (b *Behavior) clear() {
	if len(*b) == 0 {
		return
	}

	for i := range *b {
		(*b)[i] = nil
	}

	*b = (*b)[:0]
}

func (b *Behavior) peek() (receive ReceiveFunc, ok bool) {
	if length := b.len(); length > 0 {
		ok = true
		receive = (*b)[length-1]
	}

	return
}

func (b *Behavior) push(receive ReceiveFunc) {
	*b = append(*b, receive)
}

func (b *Behavior) pop() (receive ReceiveFunc, ok bool) {
	if length := b.len(); length > 0 {
		length--

		ok = true
		receive = (*b)[length]
		(*b)[length] = nil
		*b = (*b)[:length]
	}

	return
}

func (b *Behavior) len() int {
	return len(*b)
}
