package jwtx

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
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
	ok, err := Verify(tok, "s3cret")
	if err != nil || !ok {
		t.Fatalf("verify ok: %v %v", ok, err)
	}
	ok, err = Verify(tok, "wrong")
	if err != nil || ok {
		t.Fatalf("verify wrong: %v %v", ok, err)
	}
	if _, err := Sign(`[1,2]`, AlgHS256, "s3cret"); err == nil {
		t.Fatal("array claims should error")
	}
	if _, err := Sign(`{"a":1}`, AlgHS256, ""); err == nil {
		t.Fatal("empty secret should error")
	}
	if _, err := Sign(`{"a":1}`, "HS512", "k"); err == nil {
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
	ok, err := Verify(tok, kp.Public)
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	// 篡改 payload 后验签失败
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"evil"}`)) + "." + parts[2]
	if ok, err := Verify(tampered, kp.Public); err != nil || ok {
		t.Fatalf("tampered: %v %v", ok, err)
	}
	// alg 混淆：RS256 token 当作 HS256 用公钥验签必须拒绝
	other, err := GenerateKey(AlgES256)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(tok, other.Public); err == nil {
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
	ok, err := Verify(tok, kp.Public)
	if err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	// 截断签名应失败而非报错
	parts := strings.Split(tok, ".")
	bad := parts[0] + "." + parts[1] + "." + parts[2][:10]
	if ok, err := Verify(bad, kp.Public); err != nil || ok {
		t.Fatalf("bad sig: %v %v", ok, err)
	}
}
