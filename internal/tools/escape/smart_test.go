package escape

import (
	"strings"
	"testing"
)

func smartOp(cands []DecodeCandidate, op string) (string, bool) {
	for _, c := range cands {
		if c.Operation == op {
			return c.Output, true
		}
	}
	return "", false
}

func TestSmartDecodeSingleEncodings(t *testing.T) {
	cases := []struct {
		name string
		src  string
		op   string
		want string
	}{
		{"json string", EscapeJSON(`{"a":"b"}`), DecodeUnescape, `{"a":"b"}`},
		{"loose escapes", `line1\nline2\t\u4e2d`, DecodeUnescape, "line1\nline2\t中"},
		{"base64", Base64Encode("Hello, TOL", false), DecodeBase64, "Hello, TOL"},
		{"base64 url", Base64URLEncode("你好 TOL"), DecodeBase64, "你好 TOL"},
		{"data uri", "data:text/plain;base64," + Base64Encode("Hello!", false), DecodeBase64, "Hello!"},
		{"hex", HexEncode("Hello, TOL"), DecodeHex, "Hello, TOL"},
		{"hex with prefix", "0x" + HexEncode("hi"), DecodeHex, "hi"},
		{"base32", Base32Encode("hello"), DecodeBase32, "hello"},
		{"url component", "%E4%BD%A0%E5%A5%BD%20TOL", DecodeURL, "你好 TOL"},
		{"html entities", HTMLEscape(`<b>"A & B"</b>`), DecodeHTML, `<b>"A & B"</b>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cands := SmartDecodeCandidates(tc.src, SmartOptions{URLComponent: true})
			got, ok := smartOp(cands, tc.op)
			if !ok || got != tc.want {
				t.Fatalf("SmartDecodeCandidates(%q) = %+v, want op %s = %q", tc.src, cands, tc.op, tc.want)
			}
			if cands[0].Operation != tc.op {
				t.Errorf("top recommendation for %s = %s, want %s; all=%+v", tc.name, cands[0].Operation, tc.op, cands)
			}
		})
	}
}

func TestSmartDecodeURLSpaceModes(t *testing.T) {
	src := "a+b%20c"
	form := SmartDecodeCandidates(src, SmartOptions{})
	if got, ok := smartOp(form, DecodeURL); !ok || got != "a b c" {
		t.Fatalf("form URL decode = %q (%v), want a b c", got, ok)
	}
	comp := SmartDecodeCandidates(src, SmartOptions{URLComponent: true})
	if got, ok := smartOp(comp, DecodeURL); !ok || got != "a+b c" {
		t.Fatalf("component URL decode = %q (%v), want a+b c", got, ok)
	}
}

func TestSmartDecodeAvoidsFalsePositives(t *testing.T) {
	plain := []string{
		"hello world",
		"developer",
		"TOL 2026",
		"https://example.com/a?x=1",
		`C:\Users\name`,
		"a & b",
		"1234567890",
		"正常的中文文本，不是编码。",
		"SGVsbG8", // 无填充但仍是合法 Base64 的短串不应被排除
	}
	for _, s := range plain[:len(plain)-1] {
		if cands := SmartDecodeCandidates(s, SmartOptions{}); len(cands) != 0 {
			t.Errorf("plain text %q falsely detected: %+v", s, cands)
		}
	}
	if cands := SmartDecodeCandidates(plain[len(plain)-1], SmartOptions{}); len(cands) == 0 || cands[0].Operation != DecodeBase64 {
		t.Fatalf("unpadded base64 should still be detected: %+v", cands)
	}
}

func TestSmartDecodeBoundsAndNonPrintableRejects(t *testing.T) {
	if cands := SmartDecodeCandidates(strings.Repeat("A", SmartMaxBytes+1), SmartOptions{}); cands != nil {
		t.Fatalf("oversized input should skip smart detection: %+v", cands)
	}
	// 32 个 'A' 是合法 base64 但解出全 NUL，不可打印：不应建议。
	if cands := SmartDecodeCandidates(strings.Repeat("A", 32), SmartOptions{}); len(cands) != 0 {
		t.Fatalf("non-printable decode must be rejected: %+v", cands)
	}
	// 全 NUL 的十六进制不可打印，不应被 Base64/Hex 误认。
	if cands := SmartDecodeCandidates("0000000000000000", SmartOptions{}); len(cands) != 0 {
		t.Fatalf("non-printable hex must be rejected: %+v", cands)
	}
}

func TestSmartDecodeReturnsAtMostOnePerOperation(t *testing.T) {
	cands := SmartDecodeCandidates(HexEncode("abc"), SmartOptions{})
	seen := map[string]int{}
	for _, c := range cands {
		seen[c.Operation]++
	}
	for op, n := range seen {
		if n > 1 {
			t.Fatalf("duplicate candidate op %s: %+v", op, cands)
		}
	}
}
