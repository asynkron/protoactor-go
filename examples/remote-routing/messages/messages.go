// Package messages defines the messages used by the remote routing example.
package messages

// Hash returns the user key used to route a ping consistently.
func (m *Ping) Hash() string {
	return m.User
}
