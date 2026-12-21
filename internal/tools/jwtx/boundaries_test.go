package jwtx

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func fixBJWTKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

func fixBRawToken(header, payload string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(header)) + "." +
		base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".c2ln"
}

func fixBHS256Token(header, payload, secret string) string {
	input := base64.RawURLEncoding.EncodeToString([]byte(header)) + "." +
		base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestFixBBuildClaimsTTLOverflowAndBounds(t *testing.T) {
	now := time.Unix(1700000000, 0)
	// 2^40 秒（约 34865 年）：旧实现 time.Duration 溢出成负数 exp；现在应是正常未来时间。
	const bigTTL = int64(1099511627776)
	raw, err := BuildClaims(ClaimForm{TTLSeconds: bigTTL}, now)
	if err != nil {
		t.Fatalf("large TTL should be representable: %v", err)
	}
	m, err := decodeNumberObject([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	wantExp := now.Unix() + bigTTL
	if got := m["exp"].(json.Number).String(); got != strconv.FormatInt(wantExp, 10) {
		t.Fatalf("exp = %s, want %d (raw=%s)", got, wantExp, raw)
	}
	if got := m["iat"].(json.Number).String(); got != strconv.FormatInt(now.Unix(), 10) {
		t.Fatalf("iat = %s", got)
	}
	tok, err := Sign(raw, AlgHS256, "k")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(tok)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Exp == nil || *dec.Exp != wantExp || dec.Status(now) != ExpiryValid {
		t.Fatalf("decoded large TTL exp = %v (status=%v)", dec.Exp, dec.Status(now))
	}

	// int64 上界：可表示时成功；相加溢出必须返回本地化错误，不能变成过去时间。
	maxTTL := int64(math.MaxInt64) - now.Unix()
	raw, err = BuildClaims(ClaimForm{TTLSeconds: maxTTL}, now)
	if err != nil {
		t.Fatalf("MaxInt64 boundary TTL should work: %v", err)
	}
	m, _ = decodeNumberObject([]byte(raw))
	if got := m["exp"].(json.Number).String(); got != strconv.FormatInt(math.MaxInt64, 10) {
		t.Fatalf("boundary exp = %s, want MaxInt64", got)
	}
	_, err = BuildClaims(ClaimForm{TTLSeconds: maxTTL + 1}, now)
	fixBJWTKey(t, err, "err.jwt.ttl_overflow")
	_, err = BuildClaims(ClaimForm{TTLSeconds: math.MaxInt64}, now)
	fixBJWTKey(t, err, "err.jwt.ttl_overflow")
	// 超过 time.Duration 上限但仍在 int64 秒范围内也必须成功。
	if raw, err := BuildClaims(ClaimForm{TTLSeconds: int64(math.MaxInt64/int64(time.Second)) + 1}, now); err != nil {
		t.Fatalf("TTL over time.Duration range but within int64 Unix seconds should work: %v", err)
	} else if !strings.Contains(raw, `"exp":`) {
		t.Fatalf("missing exp: %s", raw)
	}
	// TTL <= 0 不写 iat / exp（保持原有行为）。
	raw, err = BuildClaims(ClaimForm{Sub: "u1", TTLSeconds: 0}, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, `"exp"`) || strings.Contains(raw, `"iat"`) {
		t.Fatalf("zero TTL should not add exp/iat: %s", raw)
	}
}

func TestFixBBuildClaimsExtraObjectAndNumbers(t *testing.T) {
	now := time.Unix(1700000000, 0)
	for _, bad := range []string{"null", "  null  ", "[]", `"text"`, "123", "true"} {
		_, err := BuildClaims(ClaimForm{Extra: bad}, now)
		fixBJWTKey(t, err, "err.jwt.claims_invalid")
	}
	// 附加声明中的大整数必须按原文保留（不能经 float64 舍入成 ...992）。
	raw, err := BuildClaims(ClaimForm{Extra: `{"big":9007199254740993,"exp":1700000000.5}`}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "9007199254740993") {
		t.Fatalf("big integer lost precision: %s", raw)
	}
	if !strings.Contains(raw, "1700000000.5") {
		t.Fatalf("fractional exp changed: %s", raw)
	}
	tok, err := Sign(raw, AlgHS256, "k")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(tok)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Exp != nil {
		t.Fatalf("fractional exp must not be truncated into Token.Exp: %d", *dec.Exp)
	}
	if dec.Status(now.Add(time.Hour)) != ExpiryUnknown {
		t.Fatalf("fractional exp should yield ExpiryUnknown, got %v", dec.Status(now.Add(time.Hour)))
	}
}

func TestFixBNumericClaimExactness(t *testing.T) {
	header := `{"alg":"HS256","typ":"JWT"}`
	now := time.Unix(1700000000, 0)
	maxI64 := int64(math.MaxInt64)
	minI64 := int64(math.MinInt64)
	ptr := func(v int64) *int64 { return &v }
	cases := []struct {
		payload string
		want    *int64
	}{
		{`{"exp":1700000000}`, ptr(1700000000)},
		{`{"exp":1700000000.9}`, nil},
		{`{"exp":1700000000.0}`, ptr(1700000000)},
		{`{"exp":1.7e9}`, ptr(1700000000)},
		{`{"exp":1e30}`, nil},
		{`{"exp":-1e30}`, nil},
		{`{"exp":9223372036854775807}`, ptr(maxI64)},
		{`{"exp":9223372036854775808}`, nil},
		{`{"exp":-9223372036854775808}`, ptr(minI64)},
		{`{"exp":-9223372036854775809}`, nil},
		{`{"exp":1e-1}`, nil},
		{`{"exp":"1700000000"}`, nil},
		{`{"exp":null}`, nil},
		{`{"exp":true}`, nil},
		{`{"sub":"no-exp"}`, nil},
	}
	for _, tc := range cases {
		tok, err := Decode(fixBRawToken(header, tc.payload))
		if err != nil {
			t.Fatalf("Decode(%s): %v", tc.payload, err)
		}
		if tc.want == nil {
			if tok.Exp != nil {
				t.Errorf("%s: Exp = %d, want nil", tc.payload, *tok.Exp)
			}
			if st := tok.Status(now); st != ExpiryUnknown {
				t.Errorf("%s: Status = %v, want ExpiryUnknown", tc.payload, st)
			}
			continue
		}
		if tok.Exp == nil || *tok.Exp != *tc.want {
			got := "<nil>"
			if tok.Exp != nil {
				got = strconv.FormatInt(*tok.Exp, 10)
			}
			t.Errorf("%s: Exp = %s, want %d", tc.payload, got, *tc.want)
		}
	}
	// 大数 / 小数只影响时间判定；PayloadClaims 仍保留原始 JSON 数值供展示。
	tok, err := Decode(fixBRawToken(header, `{"exp":1700000000.9}`))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := tok.PayloadClaims["exp"].(float64); !ok || v != 1700000000.9 {
		t.Fatalf("PayloadClaims[exp] = %#v", tok.PayloadClaims["exp"])
	}
	// iat / nbf 同样精确处理。
	tok, err = Decode(fixBRawToken(header, `{"iat":1700000000.5,"nbf":1.7e9}`))
	if err != nil {
		t.Fatal(err)
	}
	if tok.Iat != nil || tok.Nbf == nil || *tok.Nbf != 1700000000 {
		t.Fatalf("iat=%v nbf=%v", tok.Iat, tok.Nbf)
	}
}

func TestFixBSignRejectsNonObjectClaims(t *testing.T) {
	for _, bad := range []string{"null", "  null  ", "true", "false", "123", `"text"`, "[1,2]", "[]"} {
		if _, err := Sign(bad, AlgHS256, "secret"); err == nil {
			t.Fatalf("Sign(%q) should reject non-object claims", bad)
		} else {
			fixBJWTKey(t, err, "err.jwt.claims_invalid")
		}
	}
	if _, err := Sign(`{}`, AlgHS256, "secret"); err != nil {
		t.Fatalf("empty object claims should work: %v", err)
	}
}

func TestFixBDecodeRejectsNullNonObjectHeaderAndPayload(t *testing.T) {
	validHeader := `{"alg":"HS256","typ":"JWT"}`
	validPayload := `{"sub":"x"}`
	badObjects := []string{"null", "  null  ", "[]", `"text"`, "123", "true"}
	for _, bad := range badObjects {
		_, err := Decode(fixBRawToken(bad, validPayload))
		fixBJWTKey(t, err, "err.jwt.header")
		_, err = Decode(fixBRawToken(validHeader, bad))
		fixBJWTKey(t, err, "err.jwt.payload")
	}
	if _, err := Decode("null.null.null"); err == nil {
		t.Fatal("null.null.null must fail")
	} else {
		fixBJWTKey(t, err, "err.jwt.header")
	}
	// 非对象 claims 不能签发出来，验证路径也不会把它当作合法令牌。
	tok := fixBRawToken(validHeader, "null")
	if _, err := Verify(tok, "secret", AlgHS256); err == nil {
		t.Fatal("Verify must reject null payload")
	} else {
		fixBJWTKey(t, err, "err.jwt.payload")
	}
	if ok, err := Verify(tok, "secret", AlgHS256); ok || err == nil {
		t.Fatalf("null payload Verify ok=%v err=%v", ok, err)
	}
}

func TestFixBVerifyExactAlgorithmMatching(t *testing.T) {
	secret := "secret"
	payload := `{"sub":"x"}`
	// 造一个 header alg 为小写 hs256 的令牌：签名本身用 HMAC-SHA256 正确计算，
	// 但 RFC 7515 的 alg 区分大小写，不能按 HS256 接受。
	lower := fixBHS256Token(`{"alg":"hs256","typ":"JWT"}`, payload, secret)
	if ok, err := Verify(lower, secret, AlgHS256); ok {
		t.Fatal("lowercase header alg must not verify as HS256")
	} else {
		fixBJWTKey(t, err, "err.jwt.alg_mismatch")
	}
	if ok, err := VerifyHS256(lower, secret); ok || err == nil {
		t.Fatalf("VerifyHS256 lowercase alg: ok=%v err=%v", ok, err)
	} else {
		fixBJWTKey(t, err, "err.jwt.alg")
	}
	// 带空格 / 混合大小写的 header alg 同样拒绝。
	for _, badAlg := range []string{"HS256 ", " HS256", "Hs256", "hS256", "HS-256"} {
		tok := fixBHS256Token(`{"alg":"`+badAlg+`","typ":"JWT"}`, payload, secret)
		if ok, err := Verify(tok, secret, AlgHS256); ok || err == nil {
			t.Fatalf("header alg %q: ok=%v err=%v, want mismatch error", badAlg, ok, err)
		} else {
			fixBJWTKey(t, err, "err.jwt.alg_mismatch")
		}
	}
	// 期望算法参数同样精确匹配：小写 hs256 不是受支持算法名。
	valid, err := Sign(payload, AlgHS256, secret)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := Verify(valid, secret, "hs256"); ok || err == nil {
		t.Fatalf("lowercase expected alg should be rejected: ok=%v err=%v", ok, err)
	} else {
		fixBJWTKey(t, err, "err.jwt.alg_unsupported")
	}
	if ok, err := Verify(valid, secret, AlgHS256); err != nil || !ok {
		t.Fatalf("valid exact alg verify: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyHS256(valid, secret); err != nil || !ok {
		t.Fatalf("valid VerifyHS256: ok=%v err=%v", ok, err)
	}
	// 签发 API 的 alg 入参仍做兼容归一化（不是 header 比较）；产出的 header 必须是规范 HS256。
	tok, err := Sign(payload, "hs256", secret)
	if err != nil {
		t.Fatalf("Sign should normalize alg input for backward compatibility: %v", err)
	}
	dec, err := Decode(tok)
	if err != nil || dec.Algorithm != AlgHS256 {
		t.Fatalf("normalized header alg = %q err=%v", dec.Algorithm, err)
	}
	// 缺少 alg 的 header 不能通过验签。
	noAlg := fixBHS256Token(`{"typ":"JWT"}`, payload, secret)
	if ok, err := Verify(noAlg, secret, AlgHS256); ok || err == nil {
		t.Fatalf("missing alg: ok=%v err=%v", ok, err)
	} else {
		fixBJWTKey(t, err, "err.jwt.alg_mismatch")
	}
}
