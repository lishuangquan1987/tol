package hashx

import (
	"crypto/md5"
	"encoding/hex"
	"testing"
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
	// 9 位数超出 digits 默认 8 位上限 → 不可达
	_, status, _ = CrackMD5(md5hex("123456789"), CrackOptions{Mode: ModeDigits})
	if status != CrackNotFound {
		t.Errorf("超上限 9 位数应 not_found, got %s", status)
	}
}

func TestCrackMD5Lower(t *testing.T) {
	got, status, err := CrackMD5(md5hex("tol"), CrackOptions{Mode: ModeLower})
	if err != nil || status != CrackFound || got != "tol" {
		t.Errorf("lower: got=%q status=%s err=%v", got, status, err)
	}
}

func TestCrackMD5Alnum(t *testing.T) {
	got, status, err := CrackMD5(md5hex("a3f"), CrackOptions{Mode: ModeAlnum})
	if err != nil || status != CrackFound || got != "a3f" {
		t.Errorf("alnum: got=%q status=%s err=%v", got, status, err)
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

func BenchmarkCrackDigits8(b *testing.B) {
	for i := 0; i < b.N; i++ {
		CrackMD5(md5hex("99999999"), CrackOptions{Mode: ModeDigits})
	}
}
