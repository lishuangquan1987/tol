package escape

import (
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestEmptyHexAndBase32ErrorsAreLocalizedWithoutPlaceholderBugs(t *testing.T) {
	cases := []struct {
		name string
		key  string
		call func(string) (string, error)
		in   string
	}{
		{"hex_empty", "err.escape.hex_empty", HexDecode, ""},
		{"hex_blank", "err.escape.hex_empty", HexDecode, "  \n\t"},
		{"hex_prefix_only", "err.escape.hex_empty", HexDecode, "0x"},
		{"b32_empty", "err.escape.b32_empty", Base32Decode, ""},
		{"b32_blank", "err.escape.b32_empty", Base32Decode, " \n"},
		{"b32_padding_only", "err.escape.b32_empty", Base32Decode, "===="},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := c.call(c.in)
			if err == nil {
				t.Fatalf("empty input should error, got %q", out)
			}
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != c.key {
				t.Fatalf("want key %q, got %T %v", c.key, err, err)
			}
			for _, lang := range i18n.Langs() {
				text := i18n.FormatError(lang, err)
				if strings.Contains(text, "%!") || strings.Contains(text, "%v") {
					t.Fatalf("%s error has unformatted placeholder: %q", lang, text)
				}
				if strings.TrimSpace(text) == "" {
					t.Fatalf("%s error is empty", lang)
				}
			}
			// 两种语言都必须填写完整，不能回退成裸 key 或英文中文混用。
			zh := err.Error()
			en := i18n.FormatError(i18n.En, err)
			if zh == c.key || en == c.key {
				t.Fatalf("missing catalog text: zh=%q en=%q", zh, en)
			}
		})
	}

	// 非空但非法的 Hex / Base32 仍走原有错误 key，且 %v 被真实错误填充，不出现 %!。
	for _, e := range []error{
		func() error { _, err := HexDecode("zz"); return err }(),
		func() error { _, err := Base32Decode("!!!"); return err }(),
	} {
		if e == nil {
			t.Fatal("invalid non-empty input should error")
		}
		for _, lang := range i18n.Langs() {
			text := i18n.FormatError(lang, e)
			if strings.Contains(text, "%!") || strings.Contains(text, "%v") || text == "" {
				t.Fatalf("%s invalid-input error malformed: %q", lang, text)
			}
		}
	}
}

func TestBuildQueryWithExistingQueryAndFragment(t *testing.T) {
	pairs := []QueryPair{{Key: "q", Value: "new value"}}
	cases := []struct {
		base, want string
	}{
		{"https://x.test/p?a=1#frag", "https://x.test/p?a=1&q=new+value#frag"},
		{"https://x.test/p?a=1", "https://x.test/p?a=1&q=new+value"},
		{"https://x.test/p?q=old#top", "https://x.test/p?q=old&q=new+value#top"},
		{"https://x.test/p?", "https://x.test/p?q=new+value"},
		{"https://x.test/p?&#frag", "https://x.test/p?&q=new+value#frag"},
		{"https://x.test/p#frag", "https://x.test/p?q=new+value#frag"},
		{"https://x.test/p", "https://x.test/p?q=new+value"},
	}
	for _, c := range cases {
		got := BuildQuery(c.base, pairs)
		if got != c.want {
			t.Errorf("BuildQuery(%q) = %q, want %q", c.base, got, c.want)
		}
		if strings.Count(got, "?") != 1 {
			t.Errorf("BuildQuery(%q) produced %d '?' chars: %q", c.base, strings.Count(got, "?"), got)
		}
		if strings.Count(got, "#") > 1 {
			t.Errorf("fragment duplicated: %q", got)
		}
	}
	// Parse → Build 往返应稳定（含已有 query 与 fragment）。
	base, parsed := ParseQueryParams("https://x.test/search?a=1&a=2#top")
	parsed = append(parsed, QueryPair{Key: "b", Value: "x y"})
	got := BuildQuery(base, parsed)
	if want := "https://x.test/search?a=1&a=2&b=x+y#top"; got != want {
		t.Fatalf("roundtrip=%q, want %q", got, want)
	}
}
