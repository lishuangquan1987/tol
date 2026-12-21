// Package jwtx 提供 JWT 解码（header / payload）与 HS256 验签。
package jwtx

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Token 是解码后的 JWT。
type Token struct {
	HeaderJSON  string
	PayloadJSON string
	Signature   string
	Algorithm   string
	// Exp / Iat / Nbf 仅在声明是 int64 范围内的精确整数秒时设置；小数
	// （如 1700000000.9）或超出 int64 的数值（如 1e30）保持 nil，不做截断 / 溢出转换。
	Exp           *int64
	Iat           *int64
	Nbf           *int64
	PayloadClaims map[string]any
}

var errNotObject = errors.New("expected a JSON object")

// decodeObject 解析顶层 JSON 对象并拒绝 null / 数组 / 标量（json.Unmarshal 到 map
// 时 null 会静默成功，必须显式检查首字符为 '{'）。用 UseNumber 避免 1e400 这类
// 合法但超出 float64 范围的大数让整个对象解码失败；范围内的数字仍转回 float64
// 保持原有 PayloadClaims 类型，超范围的原样保留为 json.Number。
func decodeObject(raw []byte) (map[string]any, error) {
	m, err := decodeNumberObject(raw)
	if err != nil {
		return nil, err
	}
	return normalizeJSONNumbers(m).(map[string]any), nil
}

func normalizeJSONNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x
	case []any:
		for i := range x {
			x[i] = normalizeJSONNumbers(x[i])
		}
		return x
	case map[string]any:
		for k := range x {
			x[k] = normalizeJSONNumbers(x[k])
		}
		return x
	default:
		return v
	}
}

func ensureJSONEOF(dec *json.Decoder) error {
	var extra any
	switch err := dec.Decode(&extra); err {
	case io.EOF:
		return nil
	case nil:
		return errors.New("unexpected trailing content after JSON object")
	default:
		return err
	}
}

// decodeNumberObject 与 decodeObject 相同，但用 json.Number 保留数字原文，
// 供时间声明做精确整数判定。
func decodeNumberObject(raw []byte) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errNotObject
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	// 必须确认输入已完整消费：只 Decode 一次会静默接受 `{...} garbage`、`{...}{...}`
	// 或尾部注释。第二个 JSON 值必须不存在（只允许空白后返回 io.EOF）。
	if err := ensureJSONEOF(dec); err != nil {
		return nil, err
	}
	return m, nil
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
	hdr, err := decodeObject(hb)
	if err != nil {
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
	claimsRaw, err := decodeNumberObject(pb)
	if err != nil {
		return Token{}, i18n.E("err.jwt.payload", err)
	}
	claims := normalizeJSONNumbers(claimsRaw).(map[string]any)
	exact, err := decodeNumberObject(pb)
	if err != nil {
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
	t.Exp = numberClaim(exact, "exp")
	t.Iat = numberClaim(exact, "iat")
	t.Nbf = numberClaim(exact, "nbf")
	return t, nil
}

// parseIntegerSeconds 把 JSON 数字文本解析为 int64 整数秒：小数（1700000000.9）、
// 非整数科学计数法（1.5e2 以外的非整数）与超出 int64 的数值（1e30）一律返回 nil。
// 整数值的 .0 / 科学计数法写法（1700000000.0、1.7e9）按精确有理数判定后接受。
func parseIntegerSeconds(s string) *int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if !strings.ContainsAny(s, ".eE") {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil
		}
		return &n
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || !r.IsInt() {
		return nil
	}
	num := r.Num()
	if !num.IsInt64() {
		return nil
	}
	n := num.Int64()
	return &n
}

func numberClaim(m map[string]any, key string) *int64 {
	v, ok := m[key]
	if !ok {
		return nil
	}
	switch x := v.(type) {
	case json.Number:
		return parseIntegerSeconds(x.String())
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return parseIntegerSeconds(strconv.FormatFloat(x, 'g', -1, 64))
	case int64:
		n := x
		return &n
	case int:
		n := int64(x)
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
