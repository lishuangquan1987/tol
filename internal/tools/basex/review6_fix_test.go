package basex

import (
	"strings"
	"testing"
)

func TestBasexNoDigitsErrorHasNoExtraArgs(t *testing.T) {
	_, err := Parse("0x", 0)
	if err == nil {
		t.Fatal("0x without digits should error")
	}
	if msg := err.Error(); strings.Contains(msg, "%!") || strings.Contains(msg, "%q") || !strings.Contains(msg, "缺少有效数字") {
		t.Fatalf("basex no-digits error rendered raw extras: %q", msg)
	}
}
