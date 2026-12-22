//go:build windows

package platform

import "testing"

func TestWindowCapturePlatformHooks(t *testing.T) {
	if !FastWindowProbe() {
		t.Fatal("Windows GDI window probe must be available as the synchronous preview")
	}
	if err := SetWindowCloaked(0, true); err == nil {
		t.Fatal("SetWindowCloaked must reject a zero window handle")
	}
}
