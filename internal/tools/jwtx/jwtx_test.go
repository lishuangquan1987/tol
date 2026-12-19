package jwtx

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestDecode(t *testing.T) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"1","exp":4102444800}`))
	sigInput := header + "." + payload
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte(sigInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	tok := sigInput + "." + sig

	got, err := Decode(tok)
	if err != nil {
		t.Fatal(err)
	}
	if got.Algorithm != "HS256" || got.Exp == nil || *got.Exp != 4102444800 {
		t.Fatalf("decoded: %+v", got)
	}
	ok, err := VerifyHS256(tok, "secret")
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	ok, err = VerifyHS256(tok, "wrong")
	if err != nil || ok {
		t.Fatalf("verify wrong: %v %v", ok, err)
	}
	if _, err := VerifyHS256(tok, ""); err == nil {
		t.Fatal("empty secret should error")
	}
	if _, err := Decode("a.b"); err == nil {
		t.Fatal("2 parts should error")
	}
	if _, err := Decode("a.b.c"); err == nil {
		t.Fatal("invalid header should error")
	}
}

func TestVerifyAndSignHS256(t *testing.T) {
	claims := `{"sub":"42","name":"tol","exp":4102444800}`
	tok, err := Sign(claims, AlgHS256, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(tok)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Algorithm != AlgHS256 || dec.PayloadClaims["name"] != "tol" {
		t.Fatalf("decoded: %+v", dec)
	}
	ok, err := Verify(tok, "s3cret", AlgHS256)
	if err != nil || !ok {
		t.Fatalf("verify ok: %v %v", ok, err)
	}
	ok, err = Verify(tok, "wrong", AlgHS256)
	if err != nil || ok {
		t.Fatalf("verify wrong: %v %v", ok, err)
	}
	if _, err := Sign(`[1,2]`, AlgHS256, "s3cret"); err == nil {
		t.Fatal("array claims should error")
	}
	if _, err := Sign(`{"a":1}`, AlgHS256, ""); err == nil {
		t.Fatal("empty secret should error")
	}
	if _, err := Sign(`{"a":1}`, "XX999", "k"); err == nil {
		t.Fatal("unsupported alg should error")
	}
}

func TestSignVerifyRS256(t *testing.T) {
	kp, err := GenerateKey(AlgRS256)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Sign(`{"sub":"rsa"}`, AlgRS256, kp.Private)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := Verify(tok, kp.Public, AlgRS256)
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	// 篡改 payload 后验签失败
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"evil"}`)) + "." + parts[2]
	if ok, err := Verify(tampered, kp.Public, AlgRS256); err != nil || ok {
		t.Fatalf("tampered: %v %v", ok, err)
	}
	// alg 混淆：RS256 token 当作 HS256 用公钥验签必须拒绝
	other, err := GenerateKey(AlgES256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(tok, other.Public, AlgRS256); err == nil {
		t.Fatal("EC public key for RS256 should error")
	}
	if _, err := Sign(`{"a":1}`, AlgRS256, other.Private); err == nil {
		t.Fatal("EC private key for RS256 should error")
	}
}

func TestSignVerifyES256(t *testing.T) {
	kp, err := GenerateKey(AlgES256)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Sign(`{"sub":"ec","n":1.5}`, AlgES256, kp.Private)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(tok)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Algorithm != AlgES256 || !strings.Contains(dec.PayloadJSON, `1.5`) {
		t.Fatalf("decoded: %+v", dec)
	}
	ok, err := Verify(tok, kp.Public, AlgES256)
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	// 截断签名应失败而非报错
	parts := strings.Split(tok, ".")
	bad := parts[0] + "." + parts[1] + "." + parts[2][:10]
	if ok, err := Verify(bad, kp.Public, AlgES256); err != nil || ok {
		t.Fatalf("bad sig: %v %v", ok, err)
	}
}

func TestExtraAlgorithms(t *testing.T) {
	for _, alg := range []string{AlgHS384, AlgHS512, AlgRS384, AlgRS512, AlgES384, AlgES512, AlgPS256, AlgPS384, AlgPS512} {
		kp, err := GenerateKey(alg)
		if err != nil {
			t.Fatalf("%s keygen: %v", alg, err)
		}
		tok, err := Sign(`{"sub":"1"}`, alg, kp.Private)
		if err != nil {
			t.Fatalf("%s sign: %v", alg, err)
		}
		ok, err := Verify(tok, kp.Public, alg)
		if err != nil || !ok {
			t.Fatalf("%s verify: ok=%v err=%v", alg, ok, err)
		}
	}
}

func TestBuildClaimsAndStatus(t *testing.T) {
	now := time.Unix(1700000000, 0)
	raw, err := BuildClaims(ClaimForm{Sub: "u1", Iss: "tol", Extra: `{"role":"admin"}`, TTLSeconds: 60}, now)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Decode("a." + raw + ".b")
	if err == nil {
		t.Fatalf("bad token should not decode: %+v", tok)
	}
	// 用签发流程验证生成的声明
	token, err := Sign(raw, AlgHS256, "k")
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(token)
	if err != nil {
		t.Fatal(err)
	}
	if dec.PayloadClaims["sub"] != "u1" || dec.PayloadClaims["iss"] != "tol" || dec.PayloadClaims["role"] != "admin" {
		t.Fatalf("claims: %+v", dec.PayloadClaims)
	}
	if dec.Iat == nil || *dec.Iat != now.Unix() || dec.Exp == nil || *dec.Exp != now.Unix()+60 {
		t.Fatalf("iat/exp: %v %v", dec.Iat, dec.Exp)
	}
	if dec.Status(now.Add(30*time.Second)) != ExpiryValid || dec.Status(now.Add(61*time.Second)) != ExpiryExpired {
		t.Fatal("status mismatch")
	}
	if _, err := BuildClaims(ClaimForm{Extra: "[]"}, now); err == nil {
		t.Fatal("non-object extra should error")
	}
}

func TestVerifyExpectedAlgRejectsConfusion(t *testing.T) {
	kp, err := GenerateKey(AlgRS256)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Sign(`{"sub":"alice"}`, AlgRS256, kp.Private)
	if err != nil {
		t.Fatal(err)
	}
	// 期望算法与 header 不一致必须报错（不能按 header 自动选算法）
	if _, err := Verify(tok, kp.Public, AlgES256); err == nil {
		t.Fatal("alg mismatch should error")
	}
	// 算法混淆攻击：把 RSA 公钥当 HMAC 密钥伪造 HS256 token
	parts := strings.Split(tok, ".")
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	input := header + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(kp.Public))
	mac.Write([]byte(input))
	forged := input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if ok, err := Verify(forged, kp.Public, AlgHS256); err == nil || ok {
		t.Fatalf("HS256 with PEM public key should be rejected: ok=%v err=%v", ok, err)
	}
	if _, err := Sign(`{"a":1}`, AlgHS256, kp.Public); err == nil {
		t.Fatal("HS signing with PEM key should error")
	}
	// 空期望算法 / 不支持的算法
	if _, err := Verify(tok, kp.Public, ""); err == nil {
		t.Fatal("empty expected alg should error")
	}
	if _, err := Verify(tok, kp.Public, "NOPE"); err == nil {
		t.Fatal("unknown expected alg should error")
	}
}
