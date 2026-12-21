package hashx

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestNormalizeHash(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"5d41402abc4b2a76b9719d911017c592", "5d41402abc4b2a76b9719d911017c592", true},
		{"5D41402ABC4B2A76B9719D911017C592", "5d41402abc4b2a76b9719d911017c592", true},
		{"  5d41402abc4b2a76b9719d911017c592\n", "5d41402abc4b2a76b9719d911017c592", true},
		{"", "", false},
		{"abc", "", false},
		{"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", "", false},
		{"5d41402abc4b2a76b9719d911017c59", "", false}, // 31 位
	}
	for _, c := range cases {
		got, err := NormalizeHash(c.in)
		if c.ok && (err != nil || got != c.want) {
			t.Errorf("NormalizeHash(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
		if !c.ok && err == nil {
			t.Errorf("NormalizeHash(%q) 应报错", c.in)
		}
	}
}

func TestCrackMD5Dict(t *testing.T) {
	for _, pw := range []string{"123456", "password", "qwerty", "woaini", "admin888", "abc123"} {
		got, status, err := CrackMD5(md5hex(pw), CrackOptions{Mode: ModeDict})
		if err != nil {
			t.Fatalf("%s: %v", pw, err)
		}
		if status != CrackFound || got != pw {
			t.Errorf("字典反查 %s: got=%q status=%s", pw, got, status)
		}
	}
	// 字典中不存在的常见词 → not_found
	_, status, err := CrackMD5(md5hex("zzzzz-unlikely-zzzzz"), CrackOptions{Mode: ModeDict})
	if err != nil || status != CrackNotFound {
		t.Errorf("未命中应 not_found: status=%s err=%v", status, err)
	}
}

func TestCrackMD5Digits(t *testing.T) {
	got, status, err := CrackMD5(md5hex("98765"), CrackOptions{Mode: ModeDigits})
	if err != nil || status != CrackFound || got != "98765" {
		t.Errorf("digits: got=%q status=%s err=%v", got, status, err)
	}
	// 默认上限为 6 位：6 位数字必须在默认预算内完整枚举并命中。
	got, status, err = CrackMD5(md5hex("123456"), CrackOptions{Mode: ModeDigits})
	if err != nil || status != CrackFound || got != "123456" {
		t.Errorf("6-digit digits: got=%q status=%s err=%v", got, status, err)
	}
	// 9 位数不在 6 位枚举空间内：完整空间仅 1e6，应快速 not_found，
	// 不再像旧 8 位上限那样耗到预算。
	start := time.Now()
	_, status, err = CrackMD5(md5hex("123456789"), CrackOptions{Mode: ModeDigits})
	if err != nil {
		t.Fatalf("digits out of space: %v", err)
	}
	if status != CrackNotFound {
		t.Errorf("超上限 9 位数应快速 not_found, got %s", status)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("6-digit space enumeration too slow: %v", elapsed)
	}
}

func TestCrackMD5Lower(t *testing.T) {
	got, status, err := CrackMD5(md5hex("tol"), CrackOptions{Mode: ModeLower})
	if err != nil || status != CrackFound || got != "tol" {
		t.Errorf("lower: got=%q status=%s err=%v", got, status, err)
	}
	// 4 位小写是默认上限，必须命中；5 位超出空间，完整 4 位空间很快枚举完并 not_found。
	got, status, err = CrackMD5(md5hex("zzzz"), CrackOptions{Mode: ModeLower})
	if err != nil || status != CrackFound || got != "zzzz" {
		t.Errorf("4-char lower: got=%q status=%s err=%v", got, status, err)
	}
	if _, status, err := CrackMD5(md5hex("tolxy"), CrackOptions{Mode: ModeLower}); err != nil || status != CrackNotFound {
		t.Errorf("5-char lower should be out of default space → not_found: status=%s err=%v", status, err)
	}
}

func TestCrackMD5Alnum(t *testing.T) {
	got, status, err := CrackMD5(md5hex("a3f"), CrackOptions{Mode: ModeAlnum})
	if err != nil || status != CrackFound || got != "a3f" {
		t.Errorf("alnum: got=%q status=%s err=%v", got, status, err)
	}
	got, status, err = CrackMD5(md5hex("0000"), CrackOptions{Mode: ModeAlnum})
	if err != nil || status != CrackFound || got != "0000" {
		t.Errorf("4-char alnum: got=%q status=%s err=%v", got, status, err)
	}
}

func TestCrackMD5RejectsMaxLenAboveModeLimit(t *testing.T) {
	cases := []struct {
		mode CrackMode
		max  int
	}{
		{ModeDigits, 7},
		{ModeLower, 5},
		{ModeAlnum, 5},
		{ModeDict, maxDictLen + 1},
	}
	for _, c := range cases {
		_, _, err := CrackMD5(md5hex("x"), CrackOptions{Mode: c.mode, MaxLen: c.max})
		if err == nil {
			t.Errorf("%s MaxLen=%d should be rejected", c.mode, c.max)
			continue
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.hashx.crack_max_len" {
			t.Errorf("%s MaxLen=%d: want localized err.hashx.crack_max_len, got %T %v", c.mode, c.max, err, err)
			continue
		}
		for _, lang := range i18n.Langs() {
			text := i18n.FormatError(lang, err)
			if strings.Contains(text, "%!") || strings.Contains(text, "%v") || !strings.Contains(text, string(c.mode)) || !strings.Contains(text, "7") && c.mode == ModeDigits {
				t.Errorf("%s %s error malformed: %q", c.mode, lang, text)
			}
		}
		if c.mode != ModeDict && !CrackExceedsLimit(md5hex("x"), c.mode, c.max) {
			t.Errorf("CrackExceedsLimit(%s, %d) should be true", c.mode, c.max)
		}
		limit := modeMaxLen[c.mode]
		if c.mode != ModeDict && CrackExceedsLimit(md5hex("x"), c.mode, limit) {
			t.Errorf("CrackExceedsLimit(%s, %d) at default limit should be false", c.mode, limit)
		}
	}
	// 默认上限：digits 6 / lower 4 / alnum 4。
	if modeMaxLen[ModeDigits] != 6 || modeMaxLen[ModeLower] != 4 || modeMaxLen[ModeAlnum] != 4 {
		t.Fatalf("modeMaxLen = %v, want digits=6 lower=4 alnum=4", modeMaxLen)
	}
}

func TestCrackMD5MaxLenNarrow(t *testing.T) {
	// "password" 在字典里，但 MaxLen=4 截断后跳过它 → not_found
	_, status, err := CrackMD5(md5hex("password"), CrackOptions{Mode: ModeDict, MaxLen: 4})
	if err != nil || status != CrackNotFound {
		t.Errorf("MaxLen 收窄: status=%s err=%v", status, err)
	}
}

func TestCrackMD5BadInput(t *testing.T) {
	if _, _, err := CrackMD5("not-a-hash", CrackOptions{}); err == nil {
		t.Error("非法哈希应报错")
	}
	if _, _, err := CrackMD5(md5hex("x"), CrackOptions{Mode: "nope"}); err == nil {
		t.Error("未知模式应报错")
	}
}

func TestCrackMD5ContextCancelAndBudget(t *testing.T) {
	// 6 位数字完整空间约 1e6 次 MD5：给 10ms 预算仍应在预算内中止并返回 CrackBudget。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, status, err := CrackMD5Context(ctx, md5hex("999999"), CrackOptions{Mode: ModeDigits})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("context crack: %v", err)
	}
	if status != CrackBudget {
		t.Fatalf("10ms budget on 6-digit target: status=%s, want budget", status)
	}
	if elapsed > time.Second {
		t.Fatalf("context deadline not honored promptly: took %v", elapsed)
	}
	// 已取消的 context 应立即返回 CrackBudget。
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	start = time.Now()
	if _, status, err := CrackMD5Context(ctx2, md5hex("999999"), CrackOptions{Mode: ModeDigits}); err != nil || status != CrackBudget {
		t.Fatalf("canceled context: status=%s err=%v", status, err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("canceled context took %v", time.Since(start))
	}
}

func TestCrackMD5MultiInvalidHashNotSwallowed(t *testing.T) {
	for _, bad := range []string{"not-a-hash", "1234", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"} {
		plain, status := CrackMD5Multi(bad, []CrackMode{ModeDict, ModeDigits})
		if plain != "" || status != CrackInvalid {
			t.Errorf("CrackMD5Multi(%q) = %q, %s; want \"\", invalid", bad, plain, status)
		}
		if status == CrackNotFound {
			t.Fatalf("malformed hash %q must not be reported as not_found", bad)
		}
		_, status2, err := CrackMD5MultiContext(context.Background(), bad, []CrackMode{ModeDict})
		if err == nil || status2 != CrackInvalid {
			t.Errorf("CrackMD5MultiContext(%q) = %s, %v; want invalid + error", bad, status2, err)
			continue
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || !strings.HasPrefix(ie.Key, "err.hashx.crack_") {
			t.Errorf("malformed hash error should be localized crack error, got %T %v", err, err)
		}
		if text := err.Error(); strings.Contains(text, "%!") || strings.Contains(text, "%v") {
			t.Errorf("malformed error text: %q", text)
		}
	}
	// 合法哈希仍按原签名工作：多模式按顺序命中（字典 → 小写；"tol" 很快命中）。
	if plain, status := CrackMD5Multi(md5hex("tol"), []CrackMode{ModeDict, ModeLower, ModeAlnum}); status != CrackFound || plain != "tol" {
		t.Fatalf("valid multi lookup = %q, %s; want tol, found", plain, status)
	}
}

func TestCrackMD5MultiContextBudgetAndCancel(t *testing.T) {
	// digits（1e6）+ lower（4.75e5）在 10ms 预算内不可能跑完：应返回 CrackBudget。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, status, err := CrackMD5MultiContext(ctx, md5hex("999999"), []CrackMode{ModeDigits, ModeLower})
	if err != nil {
		t.Fatalf("multi context: %v", err)
	}
	if status != CrackBudget {
		t.Fatalf("status=%s, want budget", status)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("multi-mode deadline not enforced promptly: %v", elapsed)
	}
}

func TestCommonPasswords(t *testing.T) {
	pw := CommonPasswords()
	if len(pw) < 200 {
		t.Fatalf("字典过小: %d", len(pw))
	}
	seen := map[string]bool{}
	for _, p := range pw {
		if seen[p] {
			t.Errorf("字典重复项: %s", p)
		}
		seen[p] = true
		if len(p) > maxDictLen {
			t.Errorf("字典项超长: %s", p)
		}
	}
}

func BenchmarkCrackDigits(b *testing.B) {
	for i := 0; i < b.N; i++ {
		// 4 位数落在 digits 默认 6 位空间内，适合做吞吐基准。
		CrackMD5(md5hex("9999"), CrackOptions{Mode: ModeDigits})
	}
}
