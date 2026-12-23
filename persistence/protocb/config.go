package protocb

type couchbaseConfig struct {
	async            bool
	snapshotInterval int
}

// CouchbaseOption configures a Couchbase persistence provider.
type CouchbaseOption func(*couchbaseConfig)

// WithAsync returns after admitting a write, before storage completes. A provider
// admits one write at a time; subsequent submissions apply backpressure until it
// finishes. Restart waits for previously admitted writes across provider states.
func WithAsync() CouchbaseOption {
	return func(config *couchbaseConfig) {
		config.async = true
	}
}

// WithSnapshot requests automatic snapshots at a positive event interval.
// A non-positive interval disables automatic snapshot requests.
func WithSnapshot(interval int) CouchbaseOption {
	return func(config *couchbaseConfig) {
		config.snapshotInterval = interval
	}
}
