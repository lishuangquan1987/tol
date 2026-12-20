package regexx

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Preset 是常用正则预设：Key 对应 i18n 的 regex.preset.<Key>，Sample 用于“填入示例”。
type Preset struct {
	Key     string
	Pattern string
	Sample  string
}

// Presets 列出常用正则（均为 RE2 兼容写法）。
var Presets = []Preset{
	{Key: "email", Pattern: `[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`, Sample: "alice@example.com, bob@test.cn"},
	{Key: "cn_mobile", Pattern: `1[3-9][0-9]{9}`, Sample: "13800138000 / 19912345678"},
	{Key: "url", Pattern: `https?://[^\s]+`, Sample: "https://example.com/a?b=1"},
	{Key: "ipv4", Pattern: `\b((25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])\.){3}(25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])\b`, Sample: "192.168.1.1 and 10.0.0.255"},
	{Key: "date", Pattern: `\d{4}-\d{2}-\d{2}`, Sample: "2024-01-01 to 2024-12-31"},
	{Key: "time", Pattern: `\d{2}:\d{2}(:\d{2})?`, Sample: "09:30 and 18:45:00"},
	{Key: "idcard", Pattern: `[1-9]\d{5}(18|19|20)\d{2}(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])\d{3}[\dXx]`, Sample: "11010519491231002X"},
	{Key: "hexcolor", Pattern: `#(?:[0-9A-Fa-f]{6}|[0-9A-Fa-f]{3})\b`, Sample: "#2563eb and #fff"},
	{Key: "htmltag", Pattern: `<[^>]+>`, Sample: `<div class="x">hello</div>`},
	{Key: "han", Pattern: `\p{Han}+`, Sample: "Hello 世界你好 world"},
}

// Code 生成在 Go / JS / Python 中使用该正则的代码片段。
// lang 支持 "go" / "js" / "python"；replacement 非空时生成替换示例。
func Code(lang, pattern, input, replacement string) (string, error) {
	return CodeWithOptions(lang, pattern, input, replacement, Options{})
}

// CodeWithOptions 按 i / m / s 选项生成相应语言的代码片段。
func CodeWithOptions(lang, pattern, input, replacement string, opt Options) (string, error) {
	if pattern == "" {
		return "", i18n.E("err.regex.empty")
	}
	goPattern := re2Pattern(pattern, opt)
	if _, err := regexp.Compile(goPattern); err != nil {
		return "", i18n.E("err.regex.syntax", err)
	}
	if strings.TrimSpace(input) == "" {
		input = "test 123"
	}
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "go":
		pat := strconv.Quote(goPattern)
		if !strings.Contains(goPattern, "`") && !strings.ContainsAny(goPattern, "\n\r") {
			pat = "`" + goPattern + "`"
		}
		var b strings.Builder
		b.WriteString("package main\n\nimport (\n\t\"fmt\"\n\t\"regexp\"\n)\n\nfunc main() {\n")
		fmt.Fprintf(&b, "\tre := regexp.MustCompile(%s)\n", pat)
		fmt.Fprintf(&b, "\tinput := %s\n", strconv.Quote(input))
		if replacement != "" {
			fmt.Fprintf(&b, "\tout := re.ReplaceAllString(input, %s)\n\tfmt.Println(out)\n", strconv.Quote(replacement))
		} else {
			b.WriteString("\tmatches := re.FindAllStringSubmatch(input, -1)\n\tfmt.Println(matches)\n")
		}
		b.WriteString("}\n")
		return b.String(), nil
	case "js", "javascript":
		var b strings.Builder
		jsFlags := "g"
		if opt.IgnoreCase {
			jsFlags += "i"
		}
		if opt.Multiline {
			jsFlags += "m"
		}
		if opt.DotAll {
			jsFlags += "s"
		}
		if !strings.Contains(pattern, "/") && !strings.ContainsAny(pattern, "\n\r") {
			fmt.Fprintf(&b, "const re = /%s/%s;\n", pattern, jsFlags)
		} else {
			fmt.Fprintf(&b, "const re = new RegExp(%s, %s);\n", strconv.Quote(pattern), strconv.Quote(jsFlags))
		}
		fmt.Fprintf(&b, "const input = %s;\n", strconv.Quote(input))
		if replacement != "" {
			fmt.Fprintf(&b, "const out = input.replace(re, %s);\nconsole.log(out);\n", strconv.Quote(replacement))
		} else {
			b.WriteString("const matches = [...input.matchAll(re)];\nconsole.log(matches);\n")
		}
		return b.String(), nil
	case "py", "python":
		var b strings.Builder
		b.WriteString("import re\n\n")
		pyFlags := make([]string, 0, 3)
		if opt.IgnoreCase {
			pyFlags = append(pyFlags, "re.IGNORECASE")
		}
		if opt.Multiline {
			pyFlags = append(pyFlags, "re.MULTILINE")
		}
		if opt.DotAll {
			pyFlags = append(pyFlags, "re.DOTALL")
		}
		if len(pyFlags) == 0 {
			fmt.Fprintf(&b, "pattern = re.compile(%s)\n", strconv.Quote(pattern))
		} else {
			fmt.Fprintf(&b, "pattern = re.compile(%s, %s)\n", strconv.Quote(pattern), strings.Join(pyFlags, " | "))
		}
		fmt.Fprintf(&b, "text = %s\n", strconv.Quote(input))
		if replacement != "" {
			fmt.Fprintf(&b, "out = pattern.sub(%s, text)\nprint(out)\n", strconv.Quote(replacement))
		} else {
			b.WriteString("matches = [m.groups() for m in pattern.finditer(text)]\nprint(matches)\n")
		}
		return b.String(), nil
	default:
		return "", i18n.E("err.regex.lang", lang)
	}
}
