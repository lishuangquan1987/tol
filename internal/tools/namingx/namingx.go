// Package namingx 把任意命名风格拆词并转换为常见风格。
package namingx

import (
	"strings"
	"unicode"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Split 把标识符拆成单词（支持下划线、连字符、点、空格与驼峰边界）。
func Split(s string) []string {
	var words []string
	var cur []rune
	runes := []rune(strings.TrimSpace(s))
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = cur[:0]
		}
	}
	for i, r := range runes {
		if r == '_' || r == '-' || r == '.' || r == ' ' || r == '/' || r == ':' {
			flush()
			continue
		}
		if len(cur) > 0 {
			prev := cur[len(cur)-1]
			var next rune
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			// fooBar → foo | Bar；HTTPServer → HTTP | Server
			if unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && unicode.IsLower(next))) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

func lowerWords(s string) []string {
	words := Split(s)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return words
}

func titleWord(w string) string {
	r := []rune(strings.ToLower(w))
	if len(r) == 0 {
		return ""
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// To 把输入转成指定风格。style 取 snake / camel / pascal / kebab / const / dot。
func To(s, style string) (string, error) {
	words := lowerWords(s)
	if len(words) == 0 {
		return "", i18n.E("err.naming.empty")
	}
	switch style {
	case "snake":
		return strings.Join(words, "_"), nil
	case "kebab":
		return strings.Join(words, "-"), nil
	case "dot":
		return strings.Join(words, "."), nil
	case "const":
		return strings.ToUpper(strings.Join(words, "_")), nil
	case "pascal":
		var b strings.Builder
		for _, w := range words {
			b.WriteString(titleWord(w))
		}
		return b.String(), nil
	case "camel":
		var b strings.Builder
		for i, w := range words {
			if i == 0 {
				b.WriteString(w)
			} else {
				b.WriteString(titleWord(w))
			}
		}
		return b.String(), nil
	default:
		return "", i18n.E("err.naming.style", style)
	}
}
