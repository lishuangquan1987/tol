//go:build !js && !windows

package platform

import (
	"strconv"
	"strings"
	"testing"
)

func TestReview6ParseXWindowIDsKeepsTopmostWindows(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= maxXWindows+44; i++ {
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('\n')
	}
	ids := parseXWindowIDs(b.String())
	if len(ids) != maxXWindows {
		t.Fatalf("len(ids) = %d, want %d", len(ids), maxXWindows)
	}
	if ids[0] != 45 || ids[len(ids)-1] != maxXWindows+44 {
		t.Fatalf("kept window IDs range = [%d..%d], want topmost [45..%d]", ids[0], ids[len(ids)-1], maxXWindows+44)
	}
	// 容量满后再次出现的旧 ID 按最新 stacking 位置保留。
	var dup strings.Builder
	for i := 1; i <= maxXWindows; i++ {
		dup.WriteString(strconv.Itoa(i))
		dup.WriteByte('\n')
	}
	dup.WriteString(strconv.Itoa(maxXWindows + 1))
	dup.WriteByte('\n')
	dup.WriteString("1\n")
	ids = parseXWindowIDs(dup.String())
	if len(ids) != maxXWindows || ids[0] != 3 || ids[len(ids)-1] != 1 {
		t.Fatalf("evicted-then-reappeared ID ordering wrong: len=%d first=%d last=%d", len(ids), ids[0], ids[len(ids)-1])
	}
}
