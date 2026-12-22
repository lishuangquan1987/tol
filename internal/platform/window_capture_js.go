//go:build js && wasm

package platform

// SetWindowCloaked 在 Web 端不可用。
func SetWindowCloaked(uintptr, bool) error { return ErrUnsupported }

// FlushWindowComposition 在 Web 端无操作。
func FlushWindowComposition() {}
