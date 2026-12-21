package jsonx

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestJSONCBlockCommentPreservesTokenBoundary(t *testing.T) {
	// 块注释在 JSONC 中等价于空白分隔；删除后不能把两侧 token 拼成合法新值。
	for _, src := range []string{
		`[1/*c*/2]`,
		`tru/*c*/e`,
		`-/*c*/1`,
		`1e/*c*/3`,
		`{"a":1/*c*/"b"}`,
	} {
		if err := Validate(src); err == nil {
			t.Errorf("Validate(%q) = nil; token-merging block comment must stay invalid", src)
		}
		if got, err := Format(src, Options{}); err == nil || got != "" {
			t.Errorf("Format(%q) = %q, %v; want error and no output", src, got, err)
		}
	}
	// 作为真正分隔空白的块注释仍被接受，并保持原有意义。
	got, err := Format(`[1, /*c*/ 2]`, Options{})
	if err != nil || got != "[1,2]" {
		t.Fatalf("valid comment spacing Format = %q, %v", got, err)
	}
}

func TestSchemaDepthLimitIsFatalNotSilentPass(t *testing.T) {
	sch := `{"type":"string"}`
	for i := 0; i < 70; i++ {
		sch = `{"allOf":[` + sch + `]}`
	}
	issues, err := ValidateSchema(`"123"`, sch)
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.schema.too_deep" {
		t.Fatalf("too-deep schema: issues=%+v err=%v, want err.schema.too_deep", issues, err)
	}
	// anyOf 分支同样不能因深度截断而被当作通过。
	sch = `{"type":"string"}`
	for i := 0; i < 70; i++ {
		sch = `{"anyOf":[` + sch + `]}`
	}
	if issues, err := ValidateSchema(`123`, sch); err == nil {
		t.Fatalf("too-deep anyOf silently passed: issues=%+v", issues)
	}
	// 上限内的组合子仍正常拒绝不符合的文档。
	shallow := `{"allOf":[{"allOf":[{"type":"string"}]}]}`
	if issues, err := ValidateSchema(`123`, shallow); err != nil || len(issues) == 0 {
		t.Fatalf("shallow schema should report type issue: issues=%+v err=%v", issues, err)
	}
}

func TestJQNonFiniteResultLocalized(t *testing.T) {
	for _, expr := range []string{"nan", "infinite"} {
		out, err := Query("1", expr)
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.jsonx.jq_encode" || out != "" {
			t.Fatalf("Query(%q) = %q, %v; want localized err.jsonx.jq_encode", expr, out, err)
		}
		// 切换英文后同样是翻译后的前缀，而不是标准库裸错。
		if msg := ie.Localize(i18n.En); !strings.Contains(msg, "cannot be encoded as JSON") {
			t.Fatalf("localized jq encode error = %q", msg)
		}
	}
}

func TestInvalidUTF8FormatPathsAreConsistent(t *testing.T) {
	src := "{\"a\":\"\xff\"}"
	base, err := Format(src, Options{})
	if err != nil {
		t.Fatalf("default Format: %v", err)
	}
	if !utf8.ValidString(base) || !strings.Contains(base, "\uFFFD") {
		t.Fatalf("default Format did not normalize invalid UTF-8: %q", base)
	}
	sorted, err := Format(src, Options{SortKeys: true})
	if err != nil {
		t.Fatalf("SortKeys Format: %v", err)
	}
	if !utf8.ValidString(sorted) {
		t.Fatalf("SortKeys Format invalid UTF-8: %q", sorted)
	}
	escaped, err := Format(src, Options{EscapeNonASCII: true})
	if err != nil {
		t.Fatalf("EscapeNonASCII Format: %v", err)
	}
	if !utf8.ValidString(escaped) || !strings.Contains(escaped, `\ufffd`) {
		t.Fatalf("EscapeNonASCII Format = %q", escaped)
	}
	streamed, err := FormatStream(src, Options{})
	if err != nil {
		t.Fatalf("FormatStream: %v", err)
	}
	var want, got any
	if err := json.Unmarshal([]byte(base), &want); err != nil {
		t.Fatalf("base output not JSON: %v", err)
	}
	for name, out := range map[string]string{"sorted": sorted, "escaped": escaped, "streamed": streamed} {
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%s output not JSON: %v (%q)", name, err, out)
		}
		if !reflectDeepEqualJSON(got, want) {
			t.Fatalf("%s decoded %#v, want %#v (base=%q out=%q)", name, got, want, base, out)
		}
	}
}

func reflectDeepEqualJSON(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}
