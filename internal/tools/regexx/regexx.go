// Package regexx 封装正则匹配与替换（RE2，线性时间，无回溯爆炸）。
package regexx

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// MaxInputBytes 是正则处理的输入上限，防止超大文本卡住界面。
const MaxInputBytes = 4 << 20

// MaxMatches 是单次匹配返回的最大命中数：x* 这类零宽模式在长文本上可产生数百万个
// 空匹配，限制数量并在 Result.Truncated 标记，避免占满内存与界面渲染。
const MaxMatches = 10_000

const (
	// MaxOutputBytes 是替换结果的最大字节数。替换串可以引用整段输入
	// （$` / $' / $_ / $0）或重复放大，单靠输入上限无法防止内存耗尽。
	MaxOutputBytes = 8 << 20
	// maxReplaceMatches 限制 RE2 替换一次收集的匹配位置数量（避免
	// FindAll 为 4 MiB 输入上的逐字节零宽 / 单字符匹配分配数百万个切片）。
	maxReplaceMatches = 200_000
)

// replaceBuf 是带字节预算的 strings.Builder：每次追加前检查剩余额度，
// 超限立即记录本地化错误并停止写入，避免先构造巨大字符串再丢弃。
type replaceBuf struct {
	b     strings.Builder
	limit int
	err   error
}

func newReplaceBuf(limit, capHint int) *replaceBuf {
	w := &replaceBuf{limit: limit}
	if capHint > 0 && capHint < limit {
		w.b.Grow(capHint)
	}
	return w
}

func (w *replaceBuf) fail() {
	if w.err == nil {
		w.err = i18n.E("err.regex.output_too_large", w.limit>>20)
	}
}

func (w *replaceBuf) addString(s string) {
	if w.err != nil {
		return
	}
	if len(s) > w.limit-w.b.Len() {
		w.fail()
		return
	}
	w.b.WriteString(s)
}

func (w *replaceBuf) addByte(c byte) {
	if w.err != nil {
		return
	}
	if w.b.Len() >= w.limit {
		w.fail()
		return
	}
	w.b.WriteByte(c)
}

func (w *replaceBuf) result() (string, error) {
	if w.err != nil {
		return "", w.err
	}
	return w.b.String(), nil
}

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

// Options 是正则搜索选项。PCRE 选择兼容引擎，其余三项对应常用的 i / m / s 标志。
type Options struct {
	PCRE       bool
	IgnoreCase bool // i：忽略大小写
	Multiline  bool // m：^ / $ 匹配每一行
	DotAll     bool // s：. 也匹配换行
}

// re2Pattern 把界面上的 i / m / s 开关转成 Go RE2 的内联标志前缀。
// 没有启用任何标志时原样返回，保持默认行为不变。
func re2Pattern(pattern string, opt Options) string {
	var flags strings.Builder
	if opt.IgnoreCase {
		flags.WriteByte('i')
	}
	if opt.Multiline {
		flags.WriteByte('m')
	}
	if opt.DotAll {
		flags.WriteByte('s')
	}
	if flags.Len() == 0 {
		return pattern
	}
	return "(?" + flags.String() + ")" + pattern
}

// Find 返回全部匹配（含捕获组）。
func Find(pattern, input string) (Result, error) {
	return FindWithOptions(pattern, input, Options{})
}

// FindWithOptions 返回按选项执行的全部匹配（含捕获组）。
func FindWithOptions(pattern, input string, opt Options) (Result, error) {
	if opt.PCRE {
		return findPCREWith(pattern, input, opt)
	}
	if pattern == "" {
		return Result{}, i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return Result{}, i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := regexp.Compile(re2Pattern(pattern, opt))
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
	return FindWithOptions(pattern, input, Options{PCRE: pcre})
}

// ReplaceOpt 按引擎选择替换：pcre 为 true 时使用 PCRE 兼容引擎。
func ReplaceOpt(pattern, input, replacement string, pcre bool) (string, error) {
	return ReplaceWithOptions(pattern, input, replacement, Options{PCRE: pcre})
}

// Replace 用 replacement 替换全部匹配；replacement 支持 $1、${name} 语法。
func Replace(pattern, input, replacement string) (string, error) {
	return ReplaceWithOptions(pattern, input, replacement, Options{})
}

// ReplaceWithOptions 按选项替换全部匹配。
func ReplaceWithOptions(pattern, input, replacement string, opt Options) (string, error) {
	if opt.PCRE {
		return replacePCREWith(pattern, input, replacement, opt)
	}
	if pattern == "" {
		return "", i18n.E("err.regex.empty")
	}
	if len(input) > MaxInputBytes {
		return "", i18n.E("err.regex.too_large", float64(len(input))/(1<<20), float64(MaxInputBytes)/(1<<20))
	}
	re, err := regexp.Compile(re2Pattern(pattern, opt))
	if err != nil {
		return "", i18n.E("err.regex.syntax", err)
	}
	// 后续会收集每次命中的捕获组下标；与 Find 一样限制捕获组数，避免
	// FindAllStringSubmatchIndex 为大量匹配 × 大量分组分配过高内存。
	if re.NumSubexp() > 64 {
		return "", i18n.E("err.regex.groups")
	}
	// 空替换串只会删除命中文本，结果不会超过输入上限，可直接走标准库。
	if replacement == "" {
		return re.ReplaceAllString(input, ""), nil
	}
	locs := re.FindAllStringSubmatchIndex(input, maxReplaceMatches+1)
	if len(locs) > maxReplaceMatches {
		return "", i18n.E("err.regex.replace_matches", maxReplaceMatches)
	}
	out := newReplaceBuf(MaxOutputBytes, len(input))
	last := 0
	for _, loc := range locs {
		if out.err != nil {
			return "", out.err
		}
		out.addString(input[last:loc[0]])
		expandRE2(out, re, replacement, input, loc)
		last = loc[1]
	}
	out.addString(input[last:])
	return out.result()
}

// expandRE2 按 regexp.ExpandString 的语法展开单次命中，但逐段检查输出预算。
// 直接调用 ExpandString 时，共享捕获组（如 $_ / $0）可被重复引用上百万次，
// 在返回前就分配完巨大的临时字符串，因此这里自行解析 $ / $$ / $name / ${name}。
func expandRE2(out *replaceBuf, re *regexp.Regexp, template, src string, match []int) {
	for len(template) > 0 && out.err == nil {
		before, after, ok := strings.Cut(template, "$")
		if !ok {
			out.addString(template)
			return
		}
		out.addString(before)
		template = after
		if template != "" && template[0] == '$' {
			out.addByte('$')
			template = template[1:]
			continue
		}
		name, num, rest, ok := extractRE2Name(template)
		if !ok {
			out.addByte('$')
			continue
		}
		template = rest
		idx := num
		if idx < 0 {
			idx = re.SubexpIndex(name)
		}
		if idx >= 0 && 2*idx+1 < len(match) && match[2*idx] >= 0 {
			out.addString(src[match[2*idx]:match[2*idx+1]])
		}
	}
}

// extractRE2Name 对齐标准库 regexp.extract 的 $name / ${name} 解析。
func extractRE2Name(str string) (name string, num int, rest string, ok bool) {
	if str == "" {
		return
	}
	brace := false
	if str[0] == '{' {
		brace = true
		str = str[1:]
	}
	i := 0
	for i < len(str) {
		r, size := utf8.DecodeRuneInString(str[i:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			break
		}
		i += size
	}
	if i == 0 {
		return
	}
	name = str[:i]
	if brace {
		if i >= len(str) || str[i] != '}' {
			return
		}
		i++
	}
	num = 0
	for i := 0; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' || num >= 1e8 {
			num = -1
			break
		}
		num = num*10 + int(name[i]-'0')
	}
	if name[0] == '0' && len(name) > 1 {
		num = -1
	}
	rest = str[i:]
	ok = true
	return
}
