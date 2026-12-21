package jwtx

import (
	"bytes"
	"encoding/json"
	"math"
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
	// TTLSeconds 大于 0 时写入 exp = now + TTL，并自动写入 iat = now；
	// 若秒数相加会超出 int64 范围则返回 err.jwt.ttl_overflow，不会回绕成负数 / 过去时间。
	TTLSeconds int64
}

// BuildClaims 根据表单与附加 JSON 构造 Payload JSON 文本。
func BuildClaims(f ClaimForm, now time.Time) (string, error) {
	obj := map[string]any{}
	extra := strings.TrimSpace(f.Extra)
	if extra != "" {
		// 必须为 JSON 对象（拒绝 null / 数组 / 标量），并用 json.Number 保留附加声明
		// 中数字的原始精度与写法（避免经 float64 往返丢失大整数精度）。
		m, err := decodeNumberObject([]byte(extra))
		if err != nil {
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
		iat := now.Unix()
		// 直接用 Unix 秒相加（不经过 time.Duration，避免 > ~292 年时溢出），
		// 并在相加前检查 int64 溢出。
		if iat > math.MaxInt64-f.TTLSeconds {
			return "", i18n.E("err.jwt.ttl_overflow")
		}
		obj["iat"] = iat
		obj["exp"] = iat + f.TTLSeconds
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
