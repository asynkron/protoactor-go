package actor

import (
	"io"
	"log/slog"
	"testing"
)

// Only the empty-stack diagnostic needs a context. Handlers below observe
// dispatch directly, without actor scheduling or a second stack implementation.
type behaviorObservationContext struct {
	Context
}

// Logger discards diagnostics during empty-stack observations.
func (behaviorObservationContext) Logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Self supplies the PID field for the empty-stack diagnostic.
func (behaviorObservationContext) Self() *PID { return nil }

func TestBehaviorPublicTransitions(t *testing.T) {
	for _, initial := range []struct {
		name     string
		behavior Behavior
	}{
		{name: "zero value"},
		{name: "constructor", behavior: NewBehavior()},
	} {
		t.Run(initial.name, func(t *testing.T) {
			behavior := initial.behavior
			var calls []string
			handler := func(name string) ReceiveFunc {
				return func(Context) { calls = append(calls, name) }
			}
			// Expected observations are specified literally, independently of
			// Behavior's representation and any proposed Go-Lean model.
			for _, step := range []struct {
				name      string
				operation string
				handler   string
				want      string
			}{
				{name: "empty receive"},
				{name: "empty pop", operation: "pop"},
				{name: "replace empty", operation: "replace", handler: "A", want: "A"},
				{name: "push B", operation: "push", handler: "B", want: "B"},
				{name: "push C", operation: "push", handler: "C", want: "C"},
				{name: "restore B", operation: "pop", want: "B"},
				{name: "restore A", operation: "pop", want: "A"},
				{name: "push before replacement", operation: "push", handler: "B", want: "B"},
				{name: "replace whole stack", operation: "replace", handler: "C", want: "C"},
				{name: "old handlers discarded", operation: "pop"},
				{name: "empty pop again", operation: "pop"},
				{name: "reuse empty stack", operation: "push", handler: "A", want: "A"},
				{name: "drain reused stack", operation: "pop"},
			} {
				switch step.operation {
				case "replace":
					behavior.Become(handler(step.handler))
				case "push":
					behavior.BecomeStacked(handler(step.handler))
				case "pop":
					behavior.UnbecomeStacked()
				}
				calls = nil
				behavior.Receive(behaviorObservationContext{})
				if step.want == "" {
					if len(calls) != 0 {
						t.Fatalf("%s: empty behavior dispatched %v", step.name, calls)
					}
				} else if len(calls) != 1 || calls[0] != step.want {
					t.Fatalf("%s: dispatched %v, want exactly [%s]", step.name, calls, step.want)
				}
			}
		})
	}
}
