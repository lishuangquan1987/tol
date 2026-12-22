//go:build js && wasm

package platform

// SetAutostart 在 Web 端不可用。
func SetAutostart(bool) error { return ErrUnsupported }

func AutostartRegistered() (string, bool) { return "", false }

func AutostartBlocked() bool { return false }
