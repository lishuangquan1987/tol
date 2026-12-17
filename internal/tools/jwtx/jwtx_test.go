package jwtx

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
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
