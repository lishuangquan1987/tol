package regexx

import (
	"strings"
	"time"

	"github.com/dlclark/regexp2"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// PCRE 兼容模式使用 dlclark/regexp2 引擎，支持前后瞻、反向引用等 RE2 不支持的语法。
// 匹配带 2 秒超时，避免灾难性回溯卡住界面。
const pcreTimeout = 2 * time.Second

func compilePCRE(pattern string, opt Options) (*regexp2.Regexp, error) {
	var flags regexp2.RegexOptions
	if opt.IgnoreCase {
		flags |= regexp2.IgnoreCase
	}
	if opt.Multiline {
		flags |= regexp2.Multiline
	}
	if opt.DotAll {
		flags |= regexp2.Singleline
	}
	re, err := regexp2.Compile(pattern, flags)
	if err != nil {
		return nil, i18n.E("err.regex.pcre_syntax", err)
	}
	re.MatchTimeout = pcreTimeout
	return re, nil
}

func mapPCREErr(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "timeout") {
		return i18n.E("err.regex.timeout")
	}
	return i18n.E("err.regex.pcre_syntax", err)
}

// FindPCRE 用 PCRE 兼容引擎返回全部匹配（含捕获组）。
func FindPCRE(pattern, input string) (Result, error) {
	return findPCREWith(pattern, input, Options{PCRE: true})
}

func findPCREWith(pattern, input string, opt Options) (Result, error) {
	if pattern == "" {
		return Result{}, i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return Result{}, i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := compilePCRE(pattern, opt)
	if err != nil {
		return Result{}, err
	}
	res := Result{Pattern: pattern}
	m, err := re.FindStringMatch(input)
	for m != nil {
		if err != nil {
			return Result{}, mapPCREErr(err)
		}
		if len(res.Matches) >= MaxMatches {
			res.Truncated = true
			break
		}
		groups := m.Groups()
		match := Match{Text: m.String(), Index: runeToByteIndex(input, m.Index)}
		for gi := 1; gi < len(groups); gi++ {
			g := groups[gi]
			item := Group{Name: g.Name}
			if g.Name == "" || g.Name == string(rune('0'+gi)) {
				// 无名分组在 regexp2 中 Name 为数字字符串，这里统一留空交给界面编号。
				if isNumericName(g.Name) {
					item.Name = ""
				}
			}
			if len(g.Captures) > 0 {
				c := g.Captures[len(g.Captures)-1]
				item.Value = c.String()
				item.Index = runeToByteIndex(input, c.Index)
				item.Set = true
			}
			match.Groups = append(match.Groups, item)
		}
		res.Matches = append(res.Matches, match)
		m, err = re.FindNextMatch(m)
	}
	if err != nil {
		return Result{}, mapPCREErr(err)
	}
	return res, nil
}

func isNumericName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// runeToByteIndex 把 regexp2 的 rune 下标换算为字节下标，与 RE2 结果保持一致。
func runeToByteIndex(s string, runeIdx int) int {
	if runeIdx <= 0 {
		return 0
	}
	i := 0
	for byteIdx := range s {
		if i == runeIdx {
			return byteIdx
		}
		i++
	}
	return len(s)
}

// ReplacePCRE 用 PCRE 兼容引擎替换全部匹配；replacement 支持 $1 / ${name}。
func ReplacePCRE(pattern, input, replacement string) (string, error) {
	return replacePCREWith(pattern, input, replacement, Options{PCRE: true})
}

func replacePCREWith(pattern, input, replacement string, opt Options) (string, error) {
	if pattern == "" {
		return "", i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return "", i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := compilePCRE(pattern, opt)
	if err != nil {
		return "", err
	}
	out, err := re.Replace(input, replacement, -1, -1)
	if err != nil {
		return "", mapPCREErr(err)
	}
	return out, nil
}
