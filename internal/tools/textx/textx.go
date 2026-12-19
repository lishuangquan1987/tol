// Package textx 提供文本统计与常用文本整理操作（大小写、去重、排序、全半角、换行等）。
package textx

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Stats 是文本统计结果。行数按 \n / \r\n / \r 拆分，末尾换行不额外算一行。
type Stats struct {
	Runes          int // Unicode 字符数
	RunesNoSpace   int // 不含空白字符的字符数
	Bytes          int // UTF-8 字节数
	Lines          int // 总行数
	NonEmptyLines  int // 非空行数
	Words          int // 英文 / 数字等非汉字单词数
	CJK            int // 汉字数
	ReadingSeconds int // 按中文 300 字/分、单词 200/分估算的阅读秒数
}

// StatsOf 统计文本的字符、行、单词等信息。多字节字符按 rune 计数，不按字节。
func StatsOf(text string) Stats {
	st := Stats{Bytes: len(text)}
	if text == "" {
		return st
	}
	lines, _ := splitLines(text)
	st.Lines = len(lines)
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			st.NonEmptyLines++
		}
	}
	inWord := false
	for _, r := range text {
		st.Runes++
		if !unicode.IsSpace(r) {
			st.RunesNoSpace++
		}
		if unicode.Is(unicode.Han, r) {
			st.CJK++
			inWord = false
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				st.Words++
				inWord = true
			}
			continue
		}
		inWord = false
	}
	secs := float64(st.CJK)/300*60 + float64(st.Words)/200*60
	st.ReadingSeconds = int(math.Ceil(secs))
	return st
}

func normalizeNL(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// splitLines 统一换行为 \n 并拆分；末尾单个换行视为行结束符（不额外产生空行），
// trailing 报告原文本是否以换行结尾，便于行操作后保留结尾换行。
func splitLines(s string) (lines []string, trailing bool) {
	s = normalizeNL(s)
	if strings.HasSuffix(s, "\n") {
		trailing = true
		s = strings.TrimSuffix(s, "\n")
	}
	return strings.Split(s, "\n"), trailing
}

func joinLines(lines []string, trailing bool) string {
	out := strings.Join(lines, "\n")
	if trailing && len(lines) > 0 {
		out += "\n"
	}
	return out
}

// Apply 对文本执行一步整理操作；未知操作原样返回。
func Apply(text, op string) string {
	if text == "" {
		return ""
	}
	switch op {
	case "trim":
		return strings.TrimSpace(text)
	case "trim_lines":
		lines, trailing := splitLines(text)
		for i, line := range lines {
			lines[i] = strings.TrimRight(line, " \t")
		}
		return joinLines(lines, trailing)
	case "strip_bom":
		return strings.TrimPrefix(text, "\uFEFF")
	case "strip_blank":
		lines, trailing := splitLines(text)
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				out = append(out, line)
			}
		}
		return joinLines(out, trailing && len(out) > 0)
	case "dedupe":
		return dedupeLines(text, false)
	case "dedupe_ci":
		return dedupeLines(text, true)
	case "sort_asc":
		lines, trailing := splitLines(text)
		sort.Strings(lines)
		return joinLines(lines, trailing)
	case "sort_desc":
		lines, trailing := splitLines(text)
		sort.Sort(sort.Reverse(sort.StringSlice(lines)))
		return joinLines(lines, trailing)
	case "sort_len":
		lines, trailing := splitLines(text)
		sort.SliceStable(lines, func(i, j int) bool {
			li, lj := utf8.RuneCountInString(lines[i]), utf8.RuneCountInString(lines[j])
			if li != lj {
				return li < lj
			}
			return lines[i] < lines[j]
		})
		return joinLines(lines, trailing)
	case "reverse_lines":
		lines, trailing := splitLines(text)
		for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
			lines[i], lines[j] = lines[j], lines[i]
		}
		return joinLines(lines, trailing)
	case "collapse_spaces":
		lines, trailing := splitLines(text)
		for i, line := range lines {
			lines[i] = strings.Join(strings.Fields(line), " ")
		}
		return joinLines(lines, trailing)
	case "upper":
		return strings.ToUpper(text)
	case "lower":
		return strings.ToLower(text)
	case "title":
		return titleCase(text)
	case "reverse_text":
		runes := []rune(text)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes)
	case "full_to_half":
		return mapWidth(text, false)
	case "half_to_full":
		return mapWidth(text, true)
	case "crlf_to_lf":
		return normalizeNL(text)
	case "lf_to_crlf":
		return strings.ReplaceAll(normalizeNL(text), "\n", "\r\n")
	default:
		return text
	}
}

func dedupeLines(text string, ignoreCase bool) string {
	lines, trailing := splitLines(text)
	seen := make(map[string]bool, len(lines))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		key := line
		if ignoreCase {
			key = strings.ToLower(line)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, line)
	}
	return joinLines(out, trailing)
}

func titleCase(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	newWord := true
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if newWord {
				b.WriteRune(unicode.ToUpper(r))
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
			newWord = false
			continue
		}
		b.WriteRune(r)
		newWord = true
	}
	return b.String()
}

// mapWidth 在全角与半角之间转换：全角 ASCII（U+FF01–FF5E）与全角空格（U+3000）
// 对应半角 '!'–'~' 与普通空格；其它字符不变。
func mapWidth(text string, toFull bool) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case !toFull && r >= 0xFF01 && r <= 0xFF5E:
			b.WriteRune(r - 0xFEE0)
		case !toFull && r == 0x3000:
			b.WriteRune(' ')
		case toFull && r >= '!' && r <= '~':
			b.WriteRune(r + 0xFEE0)
		case toFull && r == ' ':
			b.WriteRune(0x3000)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ReplaceAll 把 find 全部替换为 repl；ignoreCase 为 true 时忽略大小写，repl 按字面量处理。
// find 为空时原样返回。
func ReplaceAll(text, find, repl string, ignoreCase bool) string {
	if find == "" {
		return text
	}
	if !ignoreCase {
		return strings.ReplaceAll(text, find, repl)
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(find))
	if err != nil {
		return strings.ReplaceAll(text, find, repl)
	}
	return re.ReplaceAllLiteralString(text, repl)
}
