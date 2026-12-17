// Package hashx 提供常见哈希、密码生成与强度评估、UUID 生成。
package hashx

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"math/big"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Item 是一组「算法名 → 十六进制摘要」。
type Item struct {
	Name  string
	Value string
}

// Hashes 计算一段文本的常见摘要。
func Hashes(s string) []Item {
	b := []byte(s)
	m := md5.Sum(b)
	s1 := sha1.Sum(b)
	s256 := sha256.Sum256(b)
	s512 := sha512.Sum512(b)
	crc := crc32.ChecksumIEEE(b)
	return []Item{
		{"MD5", hex.EncodeToString(m[:])},
		{"SHA-1", hex.EncodeToString(s1[:])},
		{"SHA-256", hex.EncodeToString(s256[:])},
		{"SHA-512", hex.EncodeToString(s512[:])},
		{"CRC32", fmt.Sprintf("%08x", crc)},
	}
}

// PasswordOptions 控制密码生成。
type PasswordOptions struct {
	Length           int
	Upper            bool
	Lower            bool
	Digits           bool
	Symbols          bool
	ExcludeAmbiguous bool
}

const (
	upperChars   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	lowerChars   = "abcdefghijklmnopqrstuvwxyz"
	digitChars   = "0123456789"
	symbolChars  = "!@#$%^&*()-_=+[]{};:,.?/"
	ambiguousSet = "0O1lI|`'\";:,.{}[]()/\\"
)

func filterAmbiguous(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !strings.ContainsRune(ambiguousSet, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func randInt(n int) (int, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

// Password 按规则生成一个密码。
func Password(opt PasswordOptions) (string, error) {
	if opt.Length <= 0 {
		return "", i18n.E("err.hashx.length_positive")
	}
	if opt.Length > 512 {
		return "", i18n.E("err.hashx.too_long")
	}
	var pools []string
	if opt.Upper {
		pools = append(pools, upperChars)
	}
	if opt.Lower {
		pools = append(pools, lowerChars)
	}
	if opt.Digits {
		pools = append(pools, digitChars)
	}
	if opt.Symbols {
		pools = append(pools, symbolChars)
	}
	if len(pools) == 0 {
		return "", i18n.E("err.hashx.no_charset")
	}
	if opt.ExcludeAmbiguous {
		for i := range pools {
			pools[i] = filterAmbiguous(pools[i])
			if pools[i] == "" {
				return "", i18n.E("err.hashx.no_available")
			}
		}
	}
	if opt.Length < len(pools) {
		return "", i18n.E("err.hashx.min_length", len(pools), len(pools))
	}
	all := strings.Join(pools, "")
	out := make([]rune, 0, opt.Length)
	for _, p := range pools {
		i, err := randInt(len(p))
		if err != nil {
			return "", err
		}
		out = append(out, rune(p[i]))
	}
	for len(out) < opt.Length {
		i, err := randInt(len(all))
		if err != nil {
			return "", err
		}
		out = append(out, rune(all[i]))
	}
	// Fisher-Yates 洗牌（加密随机）
	for i := len(out) - 1; i > 0; i-- {
		j, err := randInt(i + 1)
		if err != nil {
			return "", err
		}
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

var weakPasswords = map[string]bool{
	"123456": true, "password": true, "12345678": true, "qwerty": true,
	"123456789": true, "abc123": true, "111111": true, "iloveyou": true,
	"admin": true, "a123456": true, "password1": true, "000000": true,
}

// Strength 估算密码强度，返回 0–4 分与强度文案 key（由界面翻译）。
func Strength(pw string) (int, string) {
	if pw == "" {
		return 0, "strength.empty"
	}
	if weakPasswords[strings.ToLower(pw)] {
		return 0, "strength.weak_common"
	}
	pool := 0
	hasUpper, hasLower, hasDigit, hasSymbol := false, false, false, false
	for _, r := range pw {
		switch {
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= '0' && r <= '9':
			hasDigit = true
		default:
			hasSymbol = true
		}
	}
	if hasUpper {
		pool += 26
	}
	if hasLower {
		pool += 26
	}
	if hasDigit {
		pool += 10
	}
	if hasSymbol {
		pool += 33
	}
	if pool == 0 {
		return 0, "strength.weak"
	}
	// 粗略熵：长度 × log2(字符池)
	entropy := float64(len([]rune(pw))) * log2(float64(pool))
	// 连续相同字符、重复模式降低评分
	if hasRepeat(pw) {
		entropy *= 0.7
	}
	switch {
	case entropy < 28:
		return 1, "strength.weak_short"
	case entropy < 40:
		return 2, "strength.fair"
	case entropy < 60:
		return 3, "strength.good"
	default:
		return 4, "strength.strong"
	}
}

func log2(x float64) float64 {
	if x <= 0 {
		return 0
	}
	var r float64
	for x >= 2 {
		x /= 2
		r++
	}
	for x < 1 {
		x *= 2
		r--
	}
	return r + (x-1)*0.5
}

func hasRepeat(s string) bool {
	runes := []rune(s)
	for i := 1; i < len(runes); i++ {
		if runes[i] == runes[i-1] {
			return true
		}
	}
	return false
}

// UUIDv4 生成一个随机 UUID（v4）。
func UUIDv4() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
