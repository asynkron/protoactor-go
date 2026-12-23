// Package ctxext provides extension mechanisms for actor contexts.
package ctxext

import "sync/atomic"

// ContextExtensionID uniquely identifies a ContextExtension.
type ContextExtensionID int32

var currentContextExtensionID int32

// ContextExtension describes an extension that can be attached to an actor Context.
type ContextExtension interface {
	ExtensionID() ContextExtensionID
}

// ContextExtensionFinalizer optionally releases actor-owned resources after
// Stopped delivery, including when receiver middleware filters that message.
// Finalize runs on the owning actor and must not panic or access other actors' contexts.
type ContextExtensionFinalizer interface {
	ContextExtension
	Finalize()
}

// ContextExtensions stores registered ContextExtension values.
type ContextExtensions struct {
	extensions []ContextExtension
}

// NewContextExtensions creates an empty ContextExtensions collection.
func NewContextExtensions() *ContextExtensions {
	ex := &ContextExtensions{
		extensions: make([]ContextExtension, 3),
	}

	return ex
}

// NextContextExtensionID returns a new unique ContextExtensionID.
func NextContextExtensionID() ContextExtensionID {
	id := atomic.AddInt32(&currentContextExtensionID, 1)
	return ContextExtensionID(id)
}

// Get retrieves the ContextExtension associated with id.
func (ex *ContextExtensions) Get(id ContextExtensionID) ContextExtension {
	if id < 0 || int(id) >= len(ex.extensions) {
		return nil
	}
	return ex.extensions[id]
}

// Set registers the extension in the collection, growing the slice if needed.
func (ex *ContextExtensions) Set(extension ContextExtension) {
	if extension == nil {
		return
	}
	id := int(extension.ExtensionID())
	if id < 0 {
		return
	}
	if id >= len(ex.extensions) {
		newExtensions := make([]ContextExtension, (id+1)*2)
		copy(newExtensions, ex.extensions)
		ex.extensions = newExtensions
	}
	ex.extensions[id] = extension
}

// Finalize releases registered extensions exactly once. Actor termination calls
// it after Stopped delivery and before notifying watchers and the parent.
// It is not called during actor restart.
func (ex *ContextExtensions) Finalize() {
	extensions := ex.extensions
	ex.extensions = nil
	for _, extension := range extensions {
		if finalizer, ok := extension.(ContextExtensionFinalizer); ok {
			finalizer.Finalize()
		}
	}
}
