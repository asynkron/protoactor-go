package ctxext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type testExtension struct {
	id  ContextExtensionID
	val string
}

func (e *testExtension) ExtensionID() ContextExtensionID {
	return e.id
}

func TestContextExtensions_GetOutOfBoundsReturnsNil(t *testing.T) {
	ex := NewContextExtensions()

	assert.Nil(t, ex.Get(-1))
	assert.Nil(t, ex.Get(0))
	assert.Nil(t, ex.Get(3))
	assert.Nil(t, ex.Get(100))

	ext := &testExtension{id: ContextExtensionID(10), val: "hello"}
	ex.Set(ext)
	assert.Same(t, ext, ex.Get(10))
	assert.Nil(t, ex.Get(11))
	assert.Nil(t, ex.Get(50))

	// Nil and negative-ID extensions must not panic.
	assert.NotPanics(t, func() {
		ex.Set(nil)
		ex.Set(&testExtension{id: -1, val: "bad"})
	})
}
