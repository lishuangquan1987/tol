package jwtx

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// ClaimForm 是签发 JWT 时可表单化编辑的标准声明字段。
// Extra 是附加声明（JSON 对象文本，可与标准字段合并，冲突时表单字段优先）。
type ClaimForm struct {
	Sub   string
	Iss   string
	Aud   string
	Jti   string
	Extra string
	// TTLSeconds 大于 0 时写入 exp = now + TTL，并自动写入 iat = now。
	TTLSeconds int64
}

// BuildClaims 根据表单与附加 JSON 构造 Payload JSON 文本。
func BuildClaims(f ClaimForm, now time.Time) (string, error) {
	obj := map[string]any{}
	extra := strings.TrimSpace(f.Extra)
	if extra != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(extra), &m); err != nil {
			return "", i18n.E("err.jwt.claims_invalid", err)
		}
		for k, v := range m {
			obj[k] = v
		}
	}
	if s := strings.TrimSpace(f.Sub); s != "" {
		obj["sub"] = s
	}
	if s := strings.TrimSpace(f.Iss); s != "" {
		obj["iss"] = s
	}
	if s := strings.TrimSpace(f.Aud); s != "" {
		obj["aud"] = s
	}
	if s := strings.TrimSpace(f.Jti); s != "" {
		obj["jti"] = s
	}
	if f.TTLSeconds > 0 {
		obj["iat"] = now.Unix()
		obj["exp"] = now.Add(time.Duration(f.TTLSeconds) * time.Second).Unix()
	}
	var compact bytes.Buffer
	b, err := json.Marshal(obj)
	if err != nil {
		return "", i18n.E("err.jwt.claims_invalid", err)
	}
	if err := json.Compact(&compact, b); err != nil {
		return "", i18n.E("err.jwt.claims_invalid", err)
	}
	return compact.String(), nil
}

// Expiry 描述令牌的过期状态，供界面高亮。
type Expiry int

const (
	ExpiryUnknown Expiry = iota
	ExpiryValid
	ExpiryExpired
)

// Status 判断令牌在 now 时是否过期；exp 缺失时返回 ExpiryUnknown。
func (t Token) Status(now time.Time) Expiry {
	if t.Exp == nil {
		return ExpiryUnknown
	}
	if now.Unix() >= *t.Exp {
		return ExpiryExpired
	}
	return ExpiryValid
}
