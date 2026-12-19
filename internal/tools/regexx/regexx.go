// Package regexx 封装正则匹配与替换（RE2，线性时间，无回溯爆炸）。
package regexx

import (
	"regexp"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// MaxInputBytes 是正则处理的输入上限，防止超大文本卡住界面。
const MaxInputBytes = 4 << 20

// MaxMatches 是单次匹配返回的最大命中数：x* 这类零宽模式在长文本上可产生数百万个
// 空匹配，限制数量并在 Result.Truncated 标记，避免占满内存与界面渲染。
const MaxMatches = 10_000

// Group 是一个捕获组。
type Group struct {
	Name  string
	Value string
	Index int
	Set   bool
}

// Match 是一次命中。
type Match struct {
	Text   string
	Index  int
	Groups []Group
}

// Result 是匹配结果。
type Result struct {
	Pattern   string
	Matches   []Match
	Truncated bool // 命中数超过 MaxMatches，本次只保留前 MaxMatches 条
}

// Find 返回全部匹配（含捕获组）。
func Find(pattern, input string) (Result, error) {
	if pattern == "" {
		return Result{}, i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return Result{}, i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return Result{}, i18n.E("err.regex.syntax", err)
	}
	if re.NumSubexp() > 64 {
		return Result{}, i18n.E("err.regex.groups")
	}
	names := re.SubexpNames()
	locs := re.FindAllStringSubmatchIndex(input, MaxMatches+1)
	truncated := len(locs) > MaxMatches
	if truncated {
		locs = locs[:MaxMatches]
	}
	res := Result{Pattern: pattern, Matches: make([]Match, 0, len(locs)), Truncated: truncated}
	for _, loc := range locs {
		m := Match{Text: input[loc[0]:loc[1]], Index: loc[0]}
		for gi := 1; gi < len(loc)/2; gi++ {
			g := Group{Name: names[gi]}
			if loc[2*gi] >= 0 {
				g.Value = input[loc[2*gi]:loc[2*gi+1]]
				g.Index = loc[2*gi]
				g.Set = true
			}
			m.Groups = append(m.Groups, g)
		}
		res.Matches = append(res.Matches, m)
	}
	return res, nil
}

// FindOpt 按引擎选择匹配：pcre 为 true 时使用 PCRE 兼容引擎（支持前后瞻/反向引用）。
func FindOpt(pattern, input string, pcre bool) (Result, error) {
	if pcre {
		return FindPCRE(pattern, input)
	}
	return Find(pattern, input)
}

// ReplaceOpt 按引擎选择替换：pcre 为 true 时使用 PCRE 兼容引擎。
func ReplaceOpt(pattern, input, replacement string, pcre bool) (string, error) {
	if pcre {
		return ReplacePCRE(pattern, input, replacement)
	}
	return Replace(pattern, input, replacement)
}

// Replace 用 replacement 替换全部匹配；replacement 支持 $1、${name} 语法。
func Replace(pattern, input, replacement string) (string, error) {
	if pattern == "" {
		return "", i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return "", i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", i18n.E("err.regex.syntax", err)
	}
	return re.ReplaceAllString(input, replacement), nil
}
