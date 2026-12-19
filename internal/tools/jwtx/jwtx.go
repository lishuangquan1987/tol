// Package jwtx 提供 JWT 解码（header / payload）与 HS256 验签。
package jwtx

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Token 是解码后的 JWT。
type Token struct {
	HeaderJSON    string
	PayloadJSON   string
	Signature     string
	Algorithm     string
	Exp           *int64
	Iat           *int64
	Nbf           *int64
	PayloadClaims map[string]any
}

func decodeSegment(seg string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(seg); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(seg)
}

func compactJSON(raw []byte) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, bytes.TrimSpace(raw), "", "  "); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Decode 解码 JWT 的 header 与 payload（不校验签名）。
func Decode(token string) (Token, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Token{}, i18n.E("err.jwt.empty")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Token{}, i18n.E("err.jwt.parts", len(parts))
	}
	hb, err := decodeSegment(parts[0])
	if err != nil {
		return Token{}, i18n.E("err.jwt.header", err)
	}
	var hdr map[string]any
	if err := json.Unmarshal(hb, &hdr); err != nil {
		return Token{}, i18n.E("err.jwt.header", err)
	}
	hj, err := compactJSON(hb)
	if err != nil {
		return Token{}, i18n.E("err.jwt.header", err)
	}
	pb, err := decodeSegment(parts[1])
	if err != nil {
		return Token{}, i18n.E("err.jwt.payload", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(pb, &claims); err != nil {
		return Token{}, i18n.E("err.jwt.payload", err)
	}
	pj, err := compactJSON(pb)
	if err != nil {
		return Token{}, i18n.E("err.jwt.payload", err)
	}
	t := Token{
		HeaderJSON:    hj,
		PayloadJSON:   pj,
		Signature:     parts[2],
		PayloadClaims: claims,
	}
	if alg, ok := hdr["alg"].(string); ok {
		t.Algorithm = alg
	}
	t.Exp = numberClaim(claims, "exp")
	t.Iat = numberClaim(claims, "iat")
	t.Nbf = numberClaim(claims, "nbf")
	return t, nil
}

func numberClaim(m map[string]any, key string) *int64 {
	v, ok := m[key]
	if !ok {
		return nil
	}
	switch x := v.(type) {
	case float64:
		n := int64(x)
		return &n
	case int64:
		n := x
		return &n
	}
	return nil
}

// VerifyHS256 校验 HS256 签名。token 格式不合法或 alg 不是 HS256 时返回错误。
func VerifyHS256(token, secret string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, i18n.E("err.jwt.empty")
	}
	if strings.TrimSpace(secret) == "" {
		return false, i18n.E("err.jwt.secret_empty")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false, i18n.E("err.jwt.parts", len(parts))
	}
	t, err := Decode(token)
	if err != nil {
		return false, err
	}
	if t.Algorithm != "HS256" {
		return false, i18n.E("err.jwt.alg", t.Algorithm)
	}
	if isPEMKey(secret) {
		return false, i18n.E("err.jwt.hmac_pem")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	want := mac.Sum(nil)
	got, err := decodeSegment(parts[2])
	if err != nil {
		return false, nil
	}
	return hmac.Equal(want, got), nil
}
