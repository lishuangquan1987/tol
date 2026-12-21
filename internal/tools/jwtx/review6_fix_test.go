package jwtx

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestJWTDecodeAcceptsOutOfFloat64RangeNumbers(t *testing.T) {
	now := time.Now()
	raw, err := BuildClaims(ClaimForm{Sub: "u1", Extra: `{"big":1e400,"neg":-1e400}`, TTLSeconds: 60}, now)
	if err != nil {
		t.Fatalf("BuildClaims: %v", err)
	}
	claims, err := Sign(raw, AlgHS256, "secret")
	if err != nil {
		t.Fatalf("Sign claims with 1e400 must succeed: %v", err)
	}
	tok, err := Decode(claims)
	if err != nil {
		t.Fatalf("Decode own signed claims: %v", err)
	}
	if tok.PayloadClaims["sub"] != "u1" {
		t.Fatalf("claims sub = %v", tok.PayloadClaims["sub"])
	}
	if _, ok := tok.PayloadClaims["big"].(json.Number); !ok || tok.PayloadClaims["big"].(json.Number).String() != "1e400" {
		t.Fatalf("out-of-range claim = %#v, want json.Number(1e400)", tok.PayloadClaims["big"])
	}
	if tok.Exp == nil || *tok.Exp != now.Unix()+60 {
		t.Fatalf("exp = %v, want %d", tok.Exp, now.Unix()+60)
	}
	if !strings.Contains(tok.PayloadJSON, "1e400") {
		t.Fatalf("payload JSON lost raw number: %s", tok.PayloadJSON)
	}
	// 正常数字仍保持原来的 float64 类型，避免破坏既有调用方。
	normal, err := Decode(claims)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := normal.PayloadClaims["exp"].(float64); !ok {
		t.Fatalf("normal numeric claim type = %T, want float64", normal.PayloadClaims["exp"])
	}
	// 手工构造 payload 中的 1e400 同样可解码。
	head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	pay := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"manual","big":1e400,"exp":1e30}`))
	manual, err := Decode(head + "." + pay + ".")
	if err != nil {
		t.Fatalf("manual payload with 1e400: %v", err)
	}
	if manual.PayloadClaims["sub"] != "manual" || manual.Exp != nil {
		t.Fatalf("manual claims sub=%v exp=%v", manual.PayloadClaims["sub"], manual.Exp)
	}
}
