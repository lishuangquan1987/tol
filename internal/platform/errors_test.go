package platform

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestSentinelErrorsLocalizedAndComparable(t *testing.T) {
	cases := map[error]string{
		ErrUnsupported:       "err.platform.unsupported",
		ErrCaptureBackend:    "err.platform.capture_backend",
		ErrCapturePermission: "err.platform.capture_permission",
		ErrCaptureTimeout:    "err.platform.capture_timeout",
	}
	for err, key := range cases {
		for _, lang := range i18n.Langs() {
			if got, want := i18n.FormatError(lang, err), i18n.T(lang, key); got != want {
				t.Errorf("FormatError(%s,%v) = %q, want %q", lang, err, got, want)
			}
		}
		wrapped := fmt.Errorf("outer: %w", err)
		if !errors.Is(wrapped, err) {
			t.Errorf("wrapped %v should match errors.Is", err)
		}
		if got, want := i18n.FormatError(i18n.En, wrapped), i18n.T(i18n.En, key); got != want {
			t.Errorf("wrapped FormatError = %q, want %q", got, want)
		}
	}
}
