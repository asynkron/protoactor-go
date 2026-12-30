// Package extensions provides registration and lookup of actor extensions.
package extensions

import (
	"sync"
	"sync/atomic"
)

// ExtensionID uniquely identifies a registered Extension.
type ExtensionID int32

var currentID int32 //nolint:gochecknoglobals

// Extension defines a feature that can be plugged into the actor system.
type Extension interface {
	ExtensionID() ExtensionID
}

// Extensions holds registered Extension instances and supports concurrent access.
// An Extensions collection must not be copied after first use.
type Extensions struct {
	mu         sync.RWMutex
	extensions map[ExtensionID]Extension
}

// NewExtensions creates an empty Extensions collection.
func NewExtensions() *Extensions {
	return &Extensions{
		extensions: make(map[ExtensionID]Extension),
	}
}

// NextExtensionID returns a new unique ExtensionID.
func NextExtensionID() ExtensionID {
	id := atomic.AddInt32(&currentID, 1)

	return ExtensionID(id)
}

// Get retrieves the Extension associated with id, or nil if none is registered.
func (ex *Extensions) Get(id ExtensionID) Extension {
	ex.mu.RLock()
	defer ex.mu.RUnlock()

	return ex.extensions[id]
}

// Register stores the extension in the collection using its ExtensionID.
// Register replaces any extension previously registered with the same ID.
func (ex *Extensions) Register(extension Extension) {
	id := extension.ExtensionID()
	ex.mu.Lock()
	defer ex.mu.Unlock()

	ex.extensions[id] = extension
}
