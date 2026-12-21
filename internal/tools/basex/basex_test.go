package basex

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestParseAutoAndPrefixes(t *testing.T) {
	cases := []struct {
		in   string
		from int
		want string
	}{
		{"0xFF", 0, "255"},
		{"0b1010_1010", 0, "170"},
		{"0o17", 0, "15"},
		{"1 000 000", 0, "1000000"},
		{"-0x2A", 0, "-42"},
		{"+1010", 0, "1010"},
		{"ff", 16, "255"},
		{"0xff", 16, "255"},
		{"z", 36, "35"},
		{"777", 8, "511"},
		{"123456789012345678901234567890", 10, "123456789012345678901234567890"},
	}
	for _, c := range cases {
		n, err := Parse(c.in, c.from)
		if err != nil {
			t.Errorf("Parse(%q, %d): %v", c.in, c.from, err)
			continue
		}
		if got := n.String(); got != c.want {
			t.Errorf("Parse(%q, %d) = %s, want %s", c.in, c.from, got, c.want)
		}
	}
	// 超过 64 位的大整数精确转换
	n, err := Parse("FFFFFFFFFFFFFFFFFFFFFFFF", 16)
	if err != nil || n.String() != "79228162514264337593543950335" {
		t.Fatalf("big hex = %v, %v", n, err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		in   string
		from int
		key  string
	}{
		{"", 0, "err.basex.empty"},
		{"   ", 10, "err.basex.empty"},
		{"12", 1, "err.basex.range"},
		{"12", 37, "err.basex.range"},
		{"0x", 0, "err.basex.no_digits"},
		{"-", 10, "err.basex.no_digits"},
		{"102", 2, "err.basex.invalid"},
		{"12g", 16, "err.basex.invalid"},
		{"0x10", 10, "err.basex.invalid"},
		{strings.Repeat("9", 5000), 10, "err.basex.too_long"},
	}
	for _, c := range cases {
		_, err := Parse(c.in, c.from)
		if err == nil {
			t.Errorf("Parse(%q, %d) should fail", c.in, c.from)
			continue
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != c.key {
			t.Errorf("Parse(%q, %d) err = %v, want key %s", c.in, c.from, err, c.key)
		}
	}
	// 错误位置应指向出错的字符
	_, err := Parse("12g", 16)
	if !strings.Contains(err.Error(), "第 3 个字符") && !strings.Contains(err.Error(), "3") {
		t.Fatalf("invalid error should carry position: %v", err)
	}
}

func TestConvert(t *testing.T) {
	items, err := Convert("0x2A", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []Item{{2, "101010"}, {8, "52"}, {10, "42"}, {16, "2A"}, {36, "16"}}
	if len(items) != len(want) {
		t.Fatalf("items = %v", items)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Fatalf("item[%d] = %+v, want %+v", i, items[i], want[i])
		}
	}
	items, err = Convert("-0b101", 0)
	if err != nil || items[2].Value != "-5" || items[1].Value != "-5" {
		t.Fatalf("negative = %v, %v", items, err)
	}
	if _, err := Convert("xyz", 2); err == nil {
		t.Fatal("invalid binary should fail")
	}
}

func TestFormatInvalidBaseDoesNotPanic(t *testing.T) {
	n := big.NewInt(42)
	for _, base := range []int{-1, 0, 1, 37, 100} {
		if got := Format(n, base); got != "" {
			t.Fatalf("Format(42, %d) = %q, want empty", base, got)
		}
	}
	if Format(nil, 10) != "" {
		t.Fatal("nil should format to empty")
	}
	if got := Format(n, 16); got != "2A" {
		t.Fatalf("Format(42,16)=%q", got)
	}
}
