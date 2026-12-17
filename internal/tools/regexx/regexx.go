// Package regexx 封装正则匹配与替换（RE2，线性时间，无回溯爆炸）。
package regexx

import (
	"errors"
	"fmt"
	"regexp"
)

// MaxInputBytes 是正则处理的输入上限，防止超大文本卡住界面。
const MaxInputBytes = 4 << 20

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
	Pattern string
	Matches []Match
}

// Find 返回全部匹配（含捕获组）。
func Find(pattern, input string) (Result, error) {
	if pattern == "" {
		return Result{}, errors.New("正则表达式为空")
	}
	if len(input) > MaxInputBytes {
		return Result{}, fmt.Errorf("输入过大（%.1f MB），正则处理上限 %.0f MB", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return Result{}, fmt.Errorf("正则语法错误：%w", err)
	}
	if re.NumSubexp() > 64 {
		return Result{}, errors.New("捕获组过多（上限 64）")
	}
	names := re.SubexpNames()
	locs := re.FindAllStringSubmatchIndex(input, -1)
	res := Result{Pattern: pattern, Matches: make([]Match, 0, len(locs))}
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

// Replace 用 replacement 替换全部匹配；replacement 支持 $1、${name} 语法。
func Replace(pattern, input, replacement string) (string, error) {
	if pattern == "" {
		return "", errors.New("正则表达式为空")
	}
	if len(input) > MaxInputBytes {
		return "", fmt.Errorf("输入过大（%.1f MB），上限 %.0f MB", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", fmt.Errorf("正则语法错误：%w", err)
	}
	return re.ReplaceAllString(input, replacement), nil
}
