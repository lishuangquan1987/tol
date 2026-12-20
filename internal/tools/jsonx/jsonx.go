// Package jsonx 提供 JSON 的格式化、压缩、校验、jq 查询与结构体生成。
// 纯 Go 实现，不依赖任何 UI 包，可被桌面端、Web 端与 CLI 复用。
package jsonx

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/itchyny/gojq"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// SyntaxError 是带行列位置的 JSON 语法错误。
// Key / Args 是主体信息的 i18n 文案；Detail 是标准库返回的原始细节（不翻译）。
type SyntaxError struct {
	Line   int
	Col    int
	Key    string
	Args   []any
	Detail string
}

func (e *SyntaxError) message(l i18n.Lang) string {
	inner := e.Detail
	if e.Key != "" {
		inner = i18n.T(l, e.Key, e.Args...)
	}
	if e.Line > 0 {
		return i18n.T(l, "err.json.position", e.Line, e.Col, inner)
	}
	return inner
}

// Error 默认用简体中文渲染。
func (e *SyntaxError) Error() string { return e.message(i18n.ZhHans) }

// Localize 按指定语言渲染。
func (e *SyntaxError) Localize(l i18n.Lang) string { return e.message(l) }

// Options 控制格式化输出。
type Options struct {
	// Indent 是缩进字符串："  "、"    "、"\t"；空字符串表示压缩为一行。
	Indent string
	// SortKeys 为 true 时按键名排序。
	SortKeys bool
	// EscapeNonASCII 为 true 时把字符串中的非 ASCII 字符输出为 \uXXXX（含代理对）。
	EscapeNonASCII bool
}

// Position 把字节偏移换算成 1 起始的行、列（列按字符计数）。
func Position(src string, offset int64) (line, col int) {
	if offset < 0 {
		offset = 0
	}
	if int(offset) > len(src) {
		offset = int64(len(src))
	}
	prefix := src[:offset]
	line = 1 + strings.Count(prefix, "\n")
	if i := strings.LastIndex(prefix, "\n"); i >= 0 {
		prefix = prefix[i+1:]
	}
	col = 1 + len([]rune(prefix))
	return line, col
}

func toSyntaxError(src string, err error) error {
	switch e := err.(type) {
	case *json.SyntaxError:
		line, col := Position(src, e.Offset-1)
		return &SyntaxError{Line: line, Col: col, Detail: e.Error()}
	case *json.UnmarshalTypeError:
		line, col := Position(src, e.Offset-1)
		return &SyntaxError{Line: line, Col: col, Detail: e.Error()}
	default:
		return err
	}
}

// prepare 返回可解析的 JSON 文本：严格 JSON 原样返回；
// JSONC（注释、尾逗号）清理后若合法则返回清理结果；否则返回严格校验的错误。
func prepare(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", &SyntaxError{Key: "err.json.empty"}
	}
	// 先对原文做严格校验：行 / 列基于用户实际输入（保留前导空行与缩进），
	// 错误上下文才能准确指向出错位置，而不是指向 trim 后的第一行。
	if err := validateStrict(src); err == nil {
		return trimmed, nil
	}
	if cleaned := CleanJSONC(trimmed); cleaned != trimmed && validateStrict(cleaned) == nil {
		return strings.TrimSpace(cleaned), nil
	}
	return "", validateStrict(src)
}

// Validate 校验 JSON 语法，失败时返回带行列的 *SyntaxError。
// 支持 JSONC（// 与 /* */ 注释、尾逗号）。
func Validate(src string) error {
	_, err := prepare(src)
	return err
}

func validateStrict(src string) error {
	dec := json.NewDecoder(strings.NewReader(src))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return toSyntaxError(src, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			line, col := Position(src, dec.InputOffset())
			return &SyntaxError{Line: line, Col: col, Key: "err.json.trailing"}
		}
		return toSyntaxError(src, err)
	}
	return nil
}

// CleanJSONC 去掉 // 与 /* */ 注释以及尾逗号；字符串字面量内的内容不受影响。
func CleanJSONC(src string) string {
	return stripTrailingCommas(stripComments(src))
}

func stripComments(src string) string {
	b := []byte(src)
	out := make([]byte, 0, len(b))
	inStr := false
	escaped := false
	i := 0
	for i < len(b) {
		c := b[i]
		if inStr {
			out = append(out, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			i++
			continue
		}
		switch c {
		case '"':
			inStr = true
			out = append(out, c)
			i++
		case '/':
			if i+1 < len(b) && b[i+1] == '/' {
				for i < len(b) && b[i] != '\n' {
					i++
				}
				continue
			}
			if i+1 < len(b) && b[i+1] == '*' {
				i += 2
				for i+1 < len(b) && !(b[i] == '*' && b[i+1] == '/') {
					if b[i] == '\n' {
						out = append(out, '\n')
					}
					i++
				}
				if i+1 < len(b) {
					i += 2
				} else {
					i = len(b)
				}
				continue
			}
			out = append(out, c)
			i++
		default:
			out = append(out, c)
			i++
		}
	}
	return string(out)
}

func stripTrailingCommas(src string) string {
	b := []byte(src)
	out := make([]byte, 0, len(b))
	inStr := false
	escaped := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inStr {
			out = append(out, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out = append(out, c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(b) && (b[j] == ' ' || b[j] == '\t' || b[j] == '\n' || b[j] == '\r') {
				j++
			}
			if j < len(b) && (b[j] == '}' || b[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return string(out)
}

// Format 格式化（或压缩）JSON。错误带行列位置。
func Format(src string, opt Options) (string, error) {
	out, err := formatCore(src, opt)
	if err != nil {
		return "", err
	}
	if opt.EscapeNonASCII {
		out = EscapeNonASCII(out)
	}
	return out, nil
}

func formatCore(src string, opt Options) (string, error) {
	clean, err := prepare(src)
	if err != nil {
		return "", err
	}
	if opt.Indent == "" && !opt.SortKeys {
		var buf bytes.Buffer
		if err := json.Compact(&buf, []byte(clean)); err != nil {
			return "", toSyntaxError(clean, err)
		}
		return buf.String(), nil
	}
	if opt.SortKeys {
		dec := json.NewDecoder(strings.NewReader(clean))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return "", toSyntaxError(clean, err)
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if opt.Indent != "" {
			enc.SetIndent("", opt.Indent)
		}
		if err := enc.Encode(v); err != nil {
			return "", err
		}
		return strings.TrimRight(buf.String(), "\n"), nil
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(clean), "", opt.Indent); err != nil {
		return "", toSyntaxError(clean, err)
	}
	return buf.String(), nil
}

// EscapeNonASCII 把 JSON 文本字符串字面量中的非 ASCII 字符转成 \uXXXX（UTF-16 代理对）。
// 非字符串区域原样保留。
func EscapeNonASCII(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	inStr := false
	for i := 0; i < len(src); {
		c := src[i]
		if !inStr {
			if c == '"' {
				inStr = true
			}
			b.WriteByte(c)
			i++
			continue
		}
		if c == '\\' {
			b.WriteByte(c)
			i++
			if i < len(src) {
				b.WriteByte(src[i])
				i++
			}
			continue
		}
		if c == '"' {
			inStr = false
			b.WriteByte(c)
			i++
			continue
		}
		if c < 0x80 {
			b.WriteByte(c)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(src[i:])
		writeUnicodeEscape(&b, r)
		i += size
	}
	return b.String()
}

const hexDigits = "0123456789abcdef"

func writeUnicodeUnit(b *strings.Builder, u uint16) {
	b.WriteString(`\u`)
	b.WriteByte(hexDigits[(u>>12)&0xf])
	b.WriteByte(hexDigits[(u>>8)&0xf])
	b.WriteByte(hexDigits[(u>>4)&0xf])
	b.WriteByte(hexDigits[u&0xf])
}

func writeUnicodeEscape(b *strings.Builder, r rune) {
	if r > 0xFFFF {
		r -= 0x10000
		writeUnicodeUnit(b, uint16(0xD800+(r>>10)))
		writeUnicodeUnit(b, uint16(0xDC00+(r&0x3FF)))
		return
	}
	writeUnicodeUnit(b, uint16(r))
}

// Minify 压缩为单行 JSON。
func Minify(src string) (string, error) {
	return Format(src, Options{})
}

// Decode 解析 JSON（保留数字原文），支持 JSONC。
func Decode(src string) (any, error) {
	clean, err := prepare(src)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(clean))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, toSyntaxError(clean, err)
	}
	return v, nil
}

// Query 用 jq 表达式查询 JSON，返回格式化后的结果（多结果以换行分隔）。
func Query(src, expr string) (string, error) {
	v, err := Decode(src)
	if err != nil {
		return "", err
	}
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "." {
		return Format(src, Options{Indent: "  "})
	}
	q, err := gojq.Parse(expr)
	if err != nil {
		return "", i18n.E("err.jsonx.jq_syntax", err)
	}
	iter := q.Run(v)
	var items []any
	for {
		out, ok := iter.Next()
		if !ok {
			break
		}
		if e, ok := out.(error); ok {
			return "", i18n.E("err.jsonx.jq_run", e)
		}
		items = append(items, out)
	}
	if len(items) == 0 {
		return "", nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	for _, it := range items {
		if err := enc.Encode(it); err != nil {
			return "", err
		}
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// ---------------------------------------------------------------- 结构体生成

// ToGoStruct 根据 JSON 样例生成 Go 结构体定义。
func ToGoStruct(src, root string) (string, error) {
	v, err := Decode(src)
	if err != nil {
		return "", err
	}
	g := &goGen{taken: map[string]bool{}}
	rootName := g.declName(identOr(root, "Root"))
	if m, ok := v.(map[string]any); ok {
		g.object(rootName, m)
	} else {
		g.decls = append([]string{"type " + rootName + " " + g.typeFor(v, rootName+"Item") + "\n"}, g.decls...)
	}
	return strings.Join(g.decls, "\n"), nil
}

// ToTSInterface 根据 JSON 样例生成 TypeScript interface 定义。
func ToTSInterface(src, root string) (string, error) {
	v, err := Decode(src)
	if err != nil {
		return "", err
	}
	g := &tsGen{taken: map[string]bool{}}
	rootName := g.declName(identOr(root, "Root"))
	if m, ok := v.(map[string]any); ok {
		g.object(rootName, m)
	} else {
		g.decls = append([]string{"export type " + rootName + " = " + g.typeFor(v, rootName+"Item") + ";"}, g.decls...)
	}
	return strings.Join(g.decls, "\n") + "\n", nil
}

func identOr(s, fallback string) string {
	s = titleIdent(s)
	if s == "" {
		return fallback
	}
	return s
}

// titleIdent 把任意键名转成导出的标识符（CamelCase）。
func titleIdent(s string) string {
	var b strings.Builder
	up := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if up {
				b.WriteRune(unicode.ToUpper(r))
				up = false
			} else {
				b.WriteRune(r)
			}
		} else {
			up = true
		}
	}
	out := b.String()
	if out == "" {
		return ""
	}
	if unicode.IsDigit(rune(out[0])) {
		out = "X" + out
	}
	return out
}

func fieldName(key string, taken map[string]bool) string {
	name := titleIdent(key)
	if name == "" {
		name = "Field"
	}
	if taken[name] {
		for i := 2; ; i++ {
			cand := name + strconv.Itoa(i)
			if !taken[cand] {
				name = cand
				break
			}
		}
	}
	taken[name] = true
	return name
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

type goGen struct {
	decls []string
	taken map[string]bool
}

func (g *goGen) declName(base string) string {
	name := base
	for i := 2; g.taken[name]; i++ {
		name = base + strconv.Itoa(i)
	}
	g.taken[name] = true
	return name
}

// typeFor 返回 v 的 Go 类型表达式；对象会生成独立类型声明并返回类型名。
func (g *goGen) typeFor(v any, hint string) string {
	switch t := v.(type) {
	case map[string]any:
		if hint == "" {
			hint = "Item"
		}
		name := g.declName(hint)
		g.object(name, t)
		return name
	case []any:
		if len(t) == 0 {
			return "[]any"
		}
		return "[]" + g.typeFor(t[0], hint+"Item")
	case string:
		return "string"
	case bool:
		return "bool"
	case json.Number:
		if _, err := t.Int64(); err == nil {
			return "int64"
		}
		return "float64"
	default:
		return "any"
	}
}

func (g *goGen) object(name string, m map[string]any) {
	var b strings.Builder
	b.WriteString("type " + name + " struct {\n")
	seen := map[string]bool{}
	for _, k := range sortedKeys(m) {
		fn := fieldName(k, seen)
		b.WriteString("\t" + fn + " " + g.typeFor(m[k], fn) + " `json:\"" + k + "\"`\n")
	}
	b.WriteString("}\n")
	g.decls = append([]string{b.String()}, g.decls...)
}

type tsGen struct {
	decls []string
	taken map[string]bool
}

func (g *tsGen) declName(base string) string {
	name := base
	for i := 2; g.taken[name]; i++ {
		name = base + strconv.Itoa(i)
	}
	g.taken[name] = true
	return name
}

func (g *tsGen) typeFor(v any, hint string) string {
	switch t := v.(type) {
	case map[string]any:
		if hint == "" {
			hint = "Item"
		}
		name := g.declName(hint)
		g.object(name, t)
		return name
	case []any:
		if len(t) == 0 {
			return "any[]"
		}
		return g.typeFor(t[0], hint+"Item") + "[]"
	case string:
		return "string"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	default:
		return "any"
	}
}

func (g *tsGen) object(name string, m map[string]any) {
	var b strings.Builder
	b.WriteString("export interface " + name + " {\n")
	for _, k := range sortedKeys(m) {
		key := k
		if !isTSIdent(k) {
			key = strconv.Quote(k)
		}
		b.WriteString("  " + key + ": " + g.typeFor(m[k], titleIdent(k)) + ";\n")
	}
	b.WriteString("}")
	g.decls = append([]string{b.String()}, g.decls...)
}

func isTSIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if unicode.IsLetter(r) || r == '_' || r == '$' {
			continue
		}
		if i > 0 && (unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}
