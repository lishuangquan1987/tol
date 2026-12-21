package timex

import (
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestTimeAgoFarFutureDoesNotOverflowNegative(t *testing.T) {
	future := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{i18n.ZhHans, i18n.En} {
		got := TimeAgo(future, lang)
		if strings.Contains(got, "-") || strings.Contains(got, "%!") {
			t.Fatalf("far-future TimeAgo(%s) overflowed: %q", lang, got)
		}
		if lang == i18n.En && !strings.HasPrefix(got, "in ") {
			t.Fatalf("far-future English TimeAgo = %q, want future wording", got)
		}
	}
	past := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{i18n.ZhHans, i18n.En} {
		got := TimeAgo(past, lang)
		if strings.Contains(got, "-") || strings.Contains(got, "%!") {
			t.Fatalf("far-past TimeAgo(%s) overflowed: %q", lang, got)
		}
	}
	// 正常的时间方向判断保持：1 天前 / 1 天后。
	now := time.Now()
	if got := TimeAgo(now.Add(-24*time.Hour), i18n.En); !strings.Contains(got, "ago") {
		t.Fatalf("past TimeAgo = %q", got)
	}
	if got := TimeAgo(now.Add(24*time.Hour), i18n.En); !strings.Contains(got, "in ") {
		t.Fatalf("future TimeAgo = %q", got)
	}
}
