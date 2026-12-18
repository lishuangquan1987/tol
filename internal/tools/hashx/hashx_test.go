package hashx

import (
	"strings"
	"testing"
)

func TestHashes(t *testing.T) {
	got := map[string]string{}
	for _, it := range Hashes("abc") {
		got[it.Name] = it.Value
	}
	if got["MD5"] != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatalf("md5=%s", got["MD5"])
	}
	if got["SHA-256"] != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("sha256=%s", got["SHA-256"])
	}
}

func TestPassword(t *testing.T) {
	pw, err := Password(PasswordOptions{Length: 16, Upper: true, Lower: true, Digits: true, Symbols: true})
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(pw)) != 16 {
		t.Fatalf("len=%d", len(pw))
	}
	hasU, hasL, hasD, hasS := false, false, true, false
	for _, r := range pw {
		switch {
		case r >= 'A' && r <= 'Z':
			hasU = true
		case r >= 'a' && r <= 'z':
			hasL = true
		case r >= '0' && r <= '9':
			hasD = hasD && true
		default:
			hasS = true
		}
	}
	if !hasU || !hasL || !hasS {
		t.Fatalf("字符类型不全：%s", pw)
	}
	if _, err := Password(PasswordOptions{Length: 8}); err == nil {
		t.Fatal("未选字符类型应报错")
	}
	if _, err := Password(PasswordOptions{Length: 2, Upper: true, Lower: true, Digits: true}); err == nil {
		t.Fatal("长度不足应报错")
	}
	// 排除易混
	pw2, err := Password(PasswordOptions{Length: 64, Upper: true, Lower: true, Digits: true, ExcludeAmbiguous: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(pw2, "0O1lI") {
		t.Fatalf("仍含易混字符：%s", pw2)
	}
}

func TestStrength(t *testing.T) {
	if s, _ := Strength("123456"); s != 0 {
		t.Fatalf("弱口令 score=%d", s)
	}
	if s, _ := Strength("Xy9!kLm2#Qw7"); s < 3 {
		t.Fatalf("强密码 score=%d", s)
	}
}

func TestUUID(t *testing.T) {
	u, err := UUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	if len(u) != 36 || strings.Count(u, "-") != 4 || u[14] != '4' {
		t.Fatalf("bad uuid: %s", u)
	}
}

func TestStrengthOrdering(t *testing.T) {
	_, low := Strength("abc")
	_, high := Strength("A9!zQ2#kLm7@Xy4$")
	if low == "" || high == "" || low == high {
		t.Fatalf("low=%q high=%q", low, high)
	}
	pw, err := Password(PasswordOptions{Length: 24, Upper: true, Lower: true, Digits: true, Symbols: true})
	if err != nil || len(pw) != 24 {
		t.Fatalf("pw=%q err=%v", pw, err)
	}
}
