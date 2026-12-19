//go:build !js && !windows

package platform

import (
	"errors"
	"testing"
	"time"
)

func TestRunCaptureCmdTimeout(t *testing.T) {
	start := time.Now()
	_, err := runCaptureCmd("/bin/sh", []string{"-c", "sleep 5"}, nil, 80*time.Millisecond)
	if !errors.Is(err, ErrCaptureTimeout) {
		t.Fatalf("expected ErrCaptureTimeout, got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout took too long: %s", time.Since(start))
	}
}
