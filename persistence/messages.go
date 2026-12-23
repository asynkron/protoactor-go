package persistence

type (
	// Replay requests recovery of persisted actor state.
	Replay struct{}
	// ReplayComplete marks the end of snapshot and event recovery.
	ReplayComplete struct{}
	// OfferSnapshot supplies a snapshot to an actor.
	OfferSnapshot struct {
		Snapshot interface{}
	}
)

// RequestSnapshot asks an actor to persist its current snapshot.
type RequestSnapshot struct{}
