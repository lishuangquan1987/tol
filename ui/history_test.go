package ui

import (
	"strings"
	"testing"
	"time"
)

func TestNewHistoryItemPreviewAndFullText(t *testing.T) {
	at := time.Unix(1700000000, 0)
	// 多行输入：列表预览只取首行，Text 保留完整多行用于“重新打开”恢复
	in := "{\n  \"name\": \"tol\\n\",\n  \"ok\": true\n}\n"
	it, ok := newHistoryItem("json", in, at)
	if !ok {
		t.Fatal("multiline input should create a history item")
	}
	if it.Preview != "{" {
		t.Fatalf("preview = %q, want first line", it.Preview)
	}
	if it.Text != strings.TrimSpace(in) {
		t.Fatalf("text = %q, want full trimmed input", it.Text)
	}
	if it.ToolID != "json" || !it.At.Equal(at) {
		t.Fatalf("item meta = %+v", it)
	}
	// 空白输入不记录
	if _, ok := newHistoryItem("json", " \n\t ", at); ok {
		t.Fatal("blank input should not create a history item")
	}
}

func TestNewHistoryItemTruncation(t *testing.T) {
	at := time.Unix(1700000000, 0)
	// 首行超长：预览截断到 80 个字符（按 rune），完整输入仍保留在 Text
	longLine := strings.Repeat("汉", 120)
	it, ok := newHistoryItem("escape", longLine, at)
	if !ok {
		t.Fatal("should create history item")
	}
	if got := []rune(strings.TrimSuffix(it.Preview, "…")); len(got) != 80 || !strings.HasSuffix(it.Preview, "…") {
		t.Fatalf("preview runes = %d, want 80 + ellipsis (preview=%q)", len(got), it.Preview)
	}
	if it.Text != longLine {
		t.Fatalf("text should keep full 120-rune input, got %d runes", len([]rune(it.Text)))
	}
	// 整体超长：Text 截断到 4096 个字符 + 省略号
	huge := strings.Repeat("a", 5000)
	it, ok = newHistoryItem("json", huge, at)
	if !ok {
		t.Fatal("should create history item")
	}
	body := []rune(strings.TrimSuffix(it.Text, "…"))
	if len(body) != 4096 || !strings.HasSuffix(it.Text, "…") {
		t.Fatalf("text runes = %d, want 4096 + ellipsis", len(body))
	}
}
