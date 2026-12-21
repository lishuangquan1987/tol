package regexx

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dlclark/regexp2"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// PCRE 兼容模式使用 dlclark/regexp2 引擎，支持前后瞻、反向引用等 RE2 不支持的语法。
// 整次查找 / 替换（含 rune→byte 偏移表构建与全部后续匹配）共享 2 秒总时间预算，
// 不只依赖单次引擎调用超时，避免大量匹配时逐次超时叠加把界面卡住。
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
	if strings.Contains(strings.ToLower(err.Error()), "timeout") {
		return i18n.E("err.regex.timeout")
	}
	return i18n.E("err.regex.pcre_syntax", err)
}

func pcreTimeoutErr() error { return i18n.E("err.regex.timeout") }

// pcreRuneOffsets 一次遍历建立 rune 下标 → 字节偏移表（末尾附 len(s)）。
// regexp2 的 Match / Capture 索引均按 rune 计数，若每次匹配都从头扫描输入，
// 大量匹配（4 MiB 输入 × 上万次匹配 × 捕获组）会退化成 O(匹配数 × 输入长度)。
func pcreRuneOffsets(s string) []int {
	n := utf8.RuneCountInString(s)
	offs := make([]int, n+1)
	i := 0
	for byteIdx := range s {
		offs[i] = byteIdx
		i++
	}
	offs[n] = len(s)
	return offs
}

// pcreByteIndex 用偏移表 O(1) 把 rune 下标换算为字节下标。
func pcreByteIndex(offs []int, runeIdx, inputLen int) int {
	if runeIdx <= 0 {
		return 0
	}
	if runeIdx >= len(offs) {
		return inputLen
	}
	return offs[runeIdx]
}

// FindPCRE 用 PCRE 兼容引擎返回全部匹配（含捕获组）。
func FindPCRE(pattern, input string) (Result, error) {
	return findPCREWith(pattern, input, Options{PCRE: true})
}

func findPCREWith(pattern, input string, opt Options) (Result, error) {
	return findPCREWithin(pattern, input, opt, pcreTimeout)
}

// findPCREWithin 是带总时间预算的 PCRE 查找实现；budget 独立成参数便于测试超时路径。
func findPCREWithin(pattern, input string, opt Options, budget time.Duration) (Result, error) {
	if pattern == "" {
		return Result{}, i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return Result{}, i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	if budget <= 0 {
		return Result{}, pcreTimeoutErr()
	}
	re, err := compilePCRE(pattern, opt)
	if err != nil {
		return Result{}, err
	}
	deadline := time.Now().Add(budget)
	offs := pcreRuneOffsets(input)
	if time.Now().After(deadline) {
		return Result{}, pcreTimeoutErr()
	}
	res := Result{Pattern: pattern}
	var m *regexp2.Match
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			return Result{}, pcreTimeoutErr()
		}
		// regexp2 每次 Find 都按 re.MatchTimeout 重新计时；把剩余总预算传进去，
		// 单次灾难性回溯也不会超过整次操作的时间上限。
		re.MatchTimeout = rem
		if m == nil {
			m, err = re.FindStringMatch(input)
		} else {
			m, err = re.FindNextMatch(m)
		}
		if err != nil {
			return Result{}, mapPCREErr(err)
		}
		if m == nil {
			break
		}
		if len(res.Matches) >= MaxMatches {
			res.Truncated = true
			break
		}
		groups := m.Groups()
		match := Match{Text: m.String(), Index: pcreByteIndex(offs, m.Index, len(input))}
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
				item.Index = pcreByteIndex(offs, c.Index, len(input))
				item.Set = true
			}
			match.Groups = append(match.Groups, item)
		}
		res.Matches = append(res.Matches, match)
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

// ReplacePCRE 用 PCRE 兼容引擎替换全部匹配；replacement 支持 $1 / ${name}。
func ReplacePCRE(pattern, input, replacement string) (string, error) {
	return replacePCREWith(pattern, input, replacement, Options{PCRE: true})
}

func replacePCREWith(pattern, input, replacement string, opt Options) (string, error) {
	return replacePCREWithin(pattern, input, replacement, opt, pcreTimeout)
}

// replacePCREWithin 在共享总时间预算下逐匹配替换；替换语法与 regexp2 一致：
// $1 / ${name} / $0 / $&（整个匹配）/ $`（匹配前）/ $'（匹配后）/ $+（最后捕获组）/
// $_（整个输入）/ $$（字面 $），无法识别的 $ 序列按字面保留。
func replacePCREWithin(pattern, input, replacement string, opt Options, budget time.Duration) (string, error) {
	if pattern == "" {
		return "", i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return "", i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	if budget <= 0 {
		return "", pcreTimeoutErr()
	}
	re, err := compilePCRE(pattern, opt)
	if err != nil {
		return "", err
	}
	deadline := time.Now().Add(budget)
	offs := pcreRuneOffsets(input)
	out := newReplaceBuf(MaxOutputBytes, len(input))
	last := 0
	var m *regexp2.Match
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			return "", pcreTimeoutErr()
		}
		re.MatchTimeout = rem
		if m == nil {
			m, err = re.FindStringMatch(input)
		} else {
			m, err = re.FindNextMatch(m)
		}
		if err != nil {
			return "", mapPCREErr(err)
		}
		if m == nil {
			break
		}
		start := pcreByteIndex(offs, m.Index, len(input))
		end := pcreByteIndex(offs, m.Index+m.Length, len(input))
		if start < last {
			start, end = last, last
		}
		out.addString(input[last:start])
		writePCREExpansion(out, replacement, m, input, start, end)
		if out.err != nil {
			return "", out.err
		}
		last = end
	}
	out.addString(input[last:])
	return out.result()
}

// writePCREExpansion 展开一个匹配对应的替换串，语义对齐 regexp2 的 $ 替换规则。
func writePCREExpansion(out *replaceBuf, rep string, m *regexp2.Match, input string, start, end int) {
	groups := m.Groups()
	// $+ 指最后一个捕获组；没有任何捕获组时 regexp2 的 GroupCount()-1 == 0，
	// 即整个匹配（group 0），不能输出空串。
	lastGroup := 0
	if len(groups) > 0 {
		lastGroup = len(groups) - 1
	}
	for i := 0; i < len(rep) && out.err == nil; {
		c := rep[i]
		if c != '$' {
			out.addByte(c)
			i++
			continue
		}
		if i+1 >= len(rep) {
			out.addByte('$')
			i++
			continue
		}
		j := i + 1
		switch rep[j] {
		case '$':
			out.addByte('$')
			i = j + 1
			continue
		case '&':
			out.addString(m.String())
			i = j + 1
			continue
		case '`':
			out.addString(input[:start])
			i = j + 1
			continue
		case '\'':
			out.addString(input[end:])
			i = j + 1
			continue
		case '+':
			writePCREGroup(out, groups, lastGroup, m)
			i = j + 1
			continue
		case '_':
			out.addString(input)
			i = j + 1
			continue
		}
		angled := false
		k := j
		if rep[k] == '{' {
			angled = true
			k++
		}
		if k < len(rep) && rep[k] >= '0' && rep[k] <= '9' {
			digitStart := k
			for k < len(rep) && rep[k] >= '0' && rep[k] <= '9' {
				k++
			}
			num, err := strconv.Atoi(rep[digitStart:k])
			if err == nil && num >= 0 && num < len(groups) {
				if angled {
					if k < len(rep) && rep[k] == '}' {
						writePCREGroup(out, groups, num, m)
						i = k + 1
						continue
					}
				} else {
					writePCREGroup(out, groups, num, m)
					i = k
					continue
				}
			}
			// 未识别的数字引用：$ 按字面保留，后续字符继续按普通文本处理。
			out.addByte('$')
			i++
			continue
		}
		if angled && k < len(rep) && isPCREWordStart(rep, k) {
			name, next := scanPCREWord(rep, k)
			k = next
			if k < len(rep) && rep[k] == '}' {
				if idx := pcreGroupIndexByName(groups, name); idx >= 0 {
					writePCREGroup(out, groups, idx, m)
					i = k + 1
					continue
				}
			}
		}
		// 无法识别的 $ 序列：按 regexp2 规则只把 $ 当字面量，后续字符继续解析。
		out.addByte('$')
		i++
	}
}

func writePCREGroup(out *replaceBuf, groups []regexp2.Group, idx int, m *regexp2.Match) {
	if idx == 0 {
		out.addString(m.String())
		return
	}
	if idx < 0 || idx >= len(groups) {
		return
	}
	g := groups[idx]
	if len(g.Captures) == 0 {
		return
	}
	out.addString(g.Captures[len(g.Captures)-1].String())
}

func pcreGroupIndexByName(groups []regexp2.Group, name string) int {
	if name == "" {
		return -1
	}
	for i := 1; i < len(groups); i++ {
		if groups[i].Name == name {
			return i
		}
	}
	return -1
}

// pcreWordRune 对齐 regexp2 的 IsWordChar（字母 / 组合标记 / 数字 / 连接符）。
func pcreWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) ||
		unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Pc, r) ||
		r == '\u200c' || r == '\u200d'
}

func isPCREWordStart(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return pcreWordRune(r)
}

func scanPCREWord(s string, i int) (string, int) {
	start := i
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !pcreWordRune(r) {
			break
		}
		i += size
	}
	return s[start:i], i
}
