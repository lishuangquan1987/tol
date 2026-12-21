// Package basex 提供任意进制（2–36）大整数的解析与并列转换。
package basex

import (
	"math/big"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Bases 是并列输出的默认进制。
var Bases = []int{2, 8, 10, 16, 36}

const maxDigits = 4096

// Item 是某个进制下的转换结果（大写字母）。
type Item struct {
	Base  int
	Value string
}

// Format 把大整数格式化为指定进制的文本（10 以上字母大写）。
func Format(n *big.Int, base int) string {
	if n == nil {
		return ""
	}
	// big.Int.Text 对非法进制会 panic；公开 API 统一返回空串，调用方按不支持处理。
	if base < 2 || base > 36 {
		return ""
	}
	return strings.ToUpper(n.Text(base))
}

func digitVal(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'z':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'Z':
		return int(r-'A') + 10
	default:
		return -1
	}
}

// Parse 解析数字文本：支持负号、可选 0x / 0b / 0o 前缀、空格与下划线分隔。
// base 为 0 表示自动识别（有前缀按前缀，否则按十进制）；否则按指定进制校验。
func Parse(input string, base int) (*big.Int, error) {
	if base != 0 && (base < 2 || base > 36) {
		return nil, i18n.E("err.basex.range")
	}
	raw := strings.TrimSpace(input)
	if raw == "" {
		return nil, i18n.E("err.basex.empty")
	}
	// 去掉分隔用的空格、制表符与下划线，便于粘贴分组数字。
	var clean strings.Builder
	for _, r := range raw {
		if r == '_' || r == ' ' || r == '\t' {
			continue
		}
		clean.WriteRune(r)
	}
	s := clean.String()
	if s == "" {
		return nil, i18n.E("err.basex.empty")
	}
	neg := false
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		neg = true
		s = s[1:]
	}
	if len([]rune(s)) > maxDigits {
		return nil, i18n.E("err.basex.too_long", maxDigits)
	}
	prefix := 0
	if len(s) >= 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			prefix = 16
		case 'b', 'B':
			prefix = 2
		case 'o', 'O':
			prefix = 8
		}
	}
	effective := base
	if effective == 0 {
		if prefix > 0 {
			effective = prefix
		} else {
			effective = 10
		}
	}
	if prefix > 0 && prefix == effective {
		s = s[2:]
	}
	if s == "" {
		return nil, i18n.E("err.basex.no_digits", effective)
	}
	pos := 0
	for _, r := range s {
		pos++
		d := digitVal(r)
		if d < 0 || d >= effective {
			return nil, i18n.E("err.basex.invalid", effective, pos, string(r))
		}
	}
	n, ok := new(big.Int).SetString(strings.ToLower(s), effective)
	if !ok {
		return nil, i18n.E("err.basex.invalid", effective, 1, s)
	}
	if neg {
		n.Neg(n)
	}
	return n, nil
}

// Convert 解析输入并返回 Bases 中每个进制的转换结果。
func Convert(input string, from int) ([]Item, error) {
	n, err := Parse(input, from)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(Bases))
	for _, b := range Bases {
		items = append(items, Item{Base: b, Value: Format(n, b)})
	}
	return items, nil
}
