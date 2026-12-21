package jwtx

import (
	"strings"
	"testing"
	"time"
)

func TestFixBClaimsRejectTrailingGarbage(t *testing.T) {
	now := time.Unix(1700000000, 0)
	badExtras := []string{
		`{"role":"admin"} garbage`,
		`{"role":"admin"}garbage`,
		`{"role":"admin"}{"x":1}`,
		`{"role":"admin"} {"x":1}`,
		`{"role":"admin"} // comment`,
		`{"role":"admin"}/* comment */`,
		`{"role":"admin"}]`,
		`{"role":"admin"}}`,
		`{"role":"admin"} 123`,
		`{"role":"admin"} "tail"`,
		`{"role":"admin"},`,
	}
	for _, extra := range badExtras {
		_, err := BuildClaims(ClaimForm{Extra: extra}, now)
		if err == nil {
			t.Fatalf("BuildClaims Extra %q should reject trailing content", extra)
		}
		fixBJWTKey(t, err, "err.jwt.claims_invalid")
	}
	// 尾随空白 / 换行是合法 JSON 空白，应继续成功并保留大整数 json.Number。
	for _, extra := range []string{
		`{"role":"admin","big":9007199254740993}`,
		"  {\"role\":\"admin\",\"big\":9007199254740993}   \n\t",
	} {
		raw, err := BuildClaims(ClaimForm{Extra: extra}, now)
		if err != nil {
			t.Fatalf("BuildClaims Extra %q: %v", extra, err)
		}
		if !strings.Contains(raw, `"role":"admin"`) || !strings.Contains(raw, "9007199254740993") {
			t.Fatalf("claims lost data: %s", raw)
		}
	}

	// 同一校验也覆盖 Decode 的 payload 与 Sign 的 claims：
	// 尾随垃圾、双对象、注释不能被静默丢弃；尾随空白合法。
	header := `{"alg":"HS256","typ":"JWT"}`
	for _, bad := range []string{
		`{"sub":"x"} garbage`,
		`{"sub":"x"}{"sub":"y"}`,
		`{"sub":"x"} // note`,
	} {
		_, err := Decode(fixBRawToken(header, bad))
		if err == nil {
			t.Fatalf("Decode payload %q should reject trailing content", bad)
		}
		fixBJWTKey(t, err, "err.jwt.payload")
		if _, err := Sign(bad, AlgHS256, "secret"); err == nil {
			t.Fatalf("Sign claims %q should reject trailing content", bad)
		} else {
			fixBJWTKey(t, err, "err.jwt.claims_invalid")
		}
	}
	// 尾随空白合法：Decode 正常、Sign 成功且 payload 保留声明。
	dec, err := Decode(fixBRawToken(header, "  {\"sub\":\"x\"}  \n"))
	if err != nil || dec.PayloadClaims["sub"] != "x" {
		t.Fatalf("payload with trailing whitespace: %+v err=%v", dec.PayloadClaims, err)
	}
	tok, err := Sign("  {\"sub\":\"x\"}  \n", AlgHS256, "secret")
	if err != nil {
		t.Fatalf("Sign with trailing whitespace should work: %v", err)
	}
	dec, err = Decode(tok)
	if err != nil || dec.PayloadClaims["sub"] != "x" {
		t.Fatalf("signed trailing whitespace payload: %+v err=%v", dec.PayloadClaims, err)
	}
}
