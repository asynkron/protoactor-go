// Package actor supplies only the API needed by the analyzer fixtures.
package actor

// PID identifies an actor.
type PID struct{}

// Future is the public future contract.
type Future interface {
	// Wait waits for completion.
	Wait() error
	// Result waits for the completion value.
	Result() (any, error)
}

type infoPart interface {
	// Self returns the actor's PID.
	Self() *PID
	// Message returns the current message.
	Message() any
}

type stopperPart interface {
	// Stop requests immediate termination.
	Stop(*PID)
	// Poison requests termination after queued messages.
	Poison(*PID)
	// StopFuture requests immediate termination and returns its future.
	StopFuture(*PID) Future
	// PoisonFuture requests queued termination and returns its future.
	PoisonFuture(*PID) Future
}

// Context embeds methods just as the real actor.Context does.
type Context interface {
	infoPart
	stopperPart
}
