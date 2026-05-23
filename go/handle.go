package sdk

import (
	"runtime/cgo"
	"unsafe"
)

// NewHandle creates a CGo-safe opaque handle for v.
// The returned pointer is safe to store in C and pass back across the CGo boundary.
// Call DeleteHandle when the instance is no longer needed to prevent a memory leak.
func NewHandle(v any) unsafe.Pointer {
	h := cgo.NewHandle(v)
	return unsafe.Pointer(uintptr(h))
}

// LoadHandle retrieves the value stored under the given handle.
// Returns the zero value and false if the type assertion fails.
func LoadHandle[T any](p unsafe.Pointer) (T, bool) {
	h := cgo.Handle(uintptr(p))
	v, ok := h.Value().(T)
	return v, ok
}

// DeleteHandle releases the CGo handle, allowing the Go GC to collect the value.
// Must be called exactly once per NewHandle call.
func DeleteHandle(p unsafe.Pointer) {
	cgo.Handle(uintptr(p)).Delete()
}
