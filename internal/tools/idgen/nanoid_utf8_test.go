package idgen

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func fixBIDKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

func TestFixBNanoIDMultibyteAlphabet(t *testing.T) {
	now := time.UnixMilli(1700000000000)
	alphabets := []string{
		"你好吗",                    // 3 个 3 字节汉字
		"αβγδε",                  // 希腊字母
		"😀😃😄😁",                   // 4 字节 emoji
		"aβ中😀",                   // 混合宽度
		strings.Repeat("é", 200), // 400 字节但只有 200 个 rune：应按 rune 计长度
	}
	for _, alpha := range alphabets {
		const length = 24
		ids, err := GenerateAt(Options{Kind: NanoID, Count: 5, Length: length, Alpha: alpha}, now, bytes.NewReader(seqBytes(8192)))
		if err != nil {
			t.Fatalf("alphabet %q: %v", alpha, err)
		}
		allowed := map[rune]bool{}
		for _, r := range alpha {
			allowed[r] = true
		}
		for _, id := range ids {
			if !utf8.ValidString(id) {
				t.Fatalf("alphabet %q produced invalid UTF-8: %q (% x)", alpha, id, []byte(id))
			}
			if got := utf8.RuneCountInString(id); got != length {
				t.Fatalf("alphabet %q: id %q has %d runes, want %d runes", alpha, id, got, length)
			}
			for _, r := range id {
				if !allowed[r] {
					t.Fatalf("alphabet %q: id %q contains %q outside alphabet", alpha, id, r)
				}
			}
		}
		// 多字节字母表必须真的被用上：字节长度应大于 rune 数（除非抽样恰好全是 ASCII）。
		nonASCII := false
		for _, r := range alpha {
			if r > 0x7f {
				nonASCII = true
			}
		}
		if nonASCII && len(ids[0]) == length {
			t.Fatalf("alphabet %q: id %q has byte length == rune length; multibyte sampling looks broken", alpha, ids[0])
		}
	}
}

func TestFixBNanoIDAlphabetValidationUTF8(t *testing.T) {
	now := time.UnixMilli(1700000000000)
	// 非法 UTF-8 字母表：明确报本地化错误，不能按字节切片产出非法字符串。
	for _, bad := range []string{"\xff\xfe", "ab\xff", "\xc3"} {
		_, err := GenerateAt(Options{Kind: NanoID, Count: 1, Length: 4, Alpha: bad}, now, bytes.NewReader(seqBytes(512)))
		fixBIDKey(t, err, "err.id.alphabet_utf8")
	}
	// 长度按 rune 计：单字符多字节字母表仍过短。
	for _, bad := range []string{"你", "😀", "\u00e9"} {
		_, err := GenerateAt(Options{Kind: NanoID, Count: 1, Length: 4, Alpha: bad}, now, bytes.NewReader(seqBytes(512)))
		fixBIDKey(t, err, "err.id.alphabet")
	}
	// 256 个 rune 超上限（即使字节数也超）；255 个 rune 合法。
	if _, err := GenerateAt(Options{Kind: NanoID, Count: 1, Length: 8, Alpha: strings.Repeat("你", 256)}, now, bytes.NewReader(seqBytes(8192))); err == nil {
		t.Fatal("256-rune alphabet should error")
	} else {
		fixBIDKey(t, err, "err.id.alphabet")
	}
	if ids, err := GenerateAt(Options{Kind: NanoID, Count: 2, Length: 80, Alpha: strings.Repeat("你", 255)}, now, bytes.NewReader(seqBytes(32768))); err != nil || len(ids) != 2 || utf8.RuneCountInString(ids[0]) != 80 {
		t.Fatalf("255-rune alphabet: ids=%v err=%v", ids, err)
	}
}

// 确认 ASCII 默认字母表与自定义 ASCII 行为仍符合原测试预期。
func TestFixBNanoIDASCIIUnchanged(t *testing.T) {
	ids, err := GenerateAt(Options{Kind: NanoID, Count: 3, Length: 8, Alpha: "ab"}, time.UnixMilli(1), bytes.NewReader(bytes.Repeat([]byte{0, 1, 2, 3}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if len(id) != 8 || strings.Trim(id, "ab") != "" {
			t.Fatalf("ASCII custom alphabet result = %q", id)
		}
	}
}
