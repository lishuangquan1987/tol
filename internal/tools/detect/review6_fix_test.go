package detect

import "testing"

func TestTimestampRequiresASCIIIgnoringUnicodeDigits(t *testing.T) {
	// 5 个阿拉伯-印度数字 = 10 字节，长度恰好与 Unix 秒相同；timex 只认 ASCII 数字。
	if got := Detect("١٢٣٤٥").Kind; got == KindTimestamp {
		t.Fatalf("Arabic-Indic digits misclassified as %q", got)
	}
	for _, s := range []string{"1700000000", "1700000000000", "1700000000000000", "1700000000000000000"} {
		if got := Detect(s).Kind; got != KindTimestamp {
			t.Fatalf("ASCII timestamp %q got %q, want timestamp", s, got)
		}
	}
}
