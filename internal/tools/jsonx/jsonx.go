// Package jsonx 提供 JSON 的格式化、压缩、校验、jq 查询与结构体生成。
// 纯 Go 实现，不依赖任何 UI 包，可被桌面端、Web 端与 CLI 复用。
package jsonx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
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
		if strings.Contains(e.Error(), "unexpected end of JSON input") || strings.Contains(e.Error(), "unexpected EOF") {
			line, col := Position(src, int64(len(src)))
			return &SyntaxError{Line: line, Col: col, Key: "err.json.unexpected_eof"}
		}
		line, col := Position(src, e.Offset-1)
		return &SyntaxError{Line: line, Col: col, Detail: e.Error()}
	case *json.UnmarshalTypeError:
		line, col := Position(src, e.Offset-1)
		return &SyntaxError{Line: line, Col: col, Detail: e.Error()}
	}
	// 截断的 JSON（{"a":、[1,2,、"abc、tru 等）由标准库返回 io.ErrUnexpectedEOF，
	// 这里统一转成带末尾位置与本地化文案的 SyntaxError，界面才能显示行列与 ^。
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		line, col := Position(src, int64(len(src)))
		return &SyntaxError{Line: line, Col: col, Key: "err.json.unexpected_eof"}
	}
	return err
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
	// JSONC：在保留原始空白 / 换行的前提下清理注释与尾逗号，并把清理后文本的
	// 错误位置映射回原文（否则语法错误会错误地指向注释行）。
	cleaned, offs, unterminated := cleanJSONCMapped(src)
	if unterminated {
		// 未闭合的块注释不是合法 JSONC：旧实现会把注释静默丢到末尾并接受
		// '{"a":1} /*'，这里在输入末尾报告本地化语法错误。
		line, col := Position(src, int64(len(src)))
		return "", &SyntaxError{Line: line, Col: col, Key: "err.json.unclosed_comment"}
	}
	if cleaned != src {
		if err := validateStrict(cleaned); err == nil {
			return strings.TrimSpace(cleaned), nil
		} else {
			return "", remapJSONCError(src, cleaned, offs, err)
		}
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
	cleaned, _, _ := cleanJSONCMapped(src)
	return cleaned
}

// cleanJSONCMapped 返回清理后的文本，以及清理后每个字节在原文中的字节偏移，
// 供错误行列映射回原文使用；unterminated 报告是否存在未闭合的块注释。
func cleanJSONCMapped(src string) (string, []int, bool) {
	cleaned, offs, unterminated := stripCommentsMapped(src)
	cleaned, offs = stripTrailingCommasMapped(cleaned, offs)
	return cleaned, offs, unterminated
}

func stripCommentsMapped(src string) (string, []int, bool) {
	b := []byte(src)
	out := make([]byte, 0, len(b))
	offs := make([]int, 0, len(b))
	unterminated := false
	appendByte := func(c byte, off int) {
		out = append(out, c)
		offs = append(offs, off)
	}
	inStr := false
	escaped := false
	i := 0
	for i < len(b) {
		c := b[i]
		if inStr {
			appendByte(c, i)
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
			appendByte(c, i)
			i++
		case '/':
			if i+1 < len(b) && b[i+1] == '/' {
				for i < len(b) && b[i] != '\n' {
					i++
				}
				continue
			}
			if i+1 < len(b) && b[i+1] == '*' {
				// 注释在 JSONC 中是 token 分隔空白。删除注释时保留一个空格，
				// 避免 1/*c*/2 被拼成 12、tru/*c*/e 被拼成 true 而静默改值；
				// 注释内的换行仍然保留，错误行列的映射不变。
				appendByte(' ', i)
				i += 2
				for i+1 < len(b) && !(b[i] == '*' && b[i+1] == '/') {
					if b[i] == '\n' {
						appendByte('\n', i)
					}
					i++
				}
				if i+1 < len(b) {
					i += 2
				} else {
					// 没有找到闭合的 */：记录未闭合，清理结果仍会继续处理但不作为合法 JSONC。
					unterminated = true
					i = len(b)
				}
				continue
			}
			appendByte(c, i)
			i++
		default:
			appendByte(c, i)
			i++
		}
	}
	return string(out), offs, unterminated
}

func stripTrailingCommasMapped(src string, offs []int) (string, []int) {
	b := []byte(src)
	out := make([]byte, 0, len(b))
	outOffs := make([]int, 0, len(b))
	appendAt := func(i int) {
		out = append(out, b[i])
		outOffs = append(outOffs, offs[i])
	}
	inStr := false
	escaped := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inStr {
			appendAt(i)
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
			appendAt(i)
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
		appendAt(i)
	}
	return string(out), outOffs
}

// byteOffsetAtPosition 把清理后文本的（1 起始行、列，列按 rune 计数）换算成字节偏移。
func byteOffsetAtPosition(s string, line, col int) int {
	if line < 1 {
		return 0
	}
	cur := 1
	i := 0
	for i < len(s) && cur < line {
		if s[i] == '\n' {
			cur++
		}
		i++
	}
	if cur < line {
		return len(s)
	}
	for c := 1; c < col && i < len(s); c++ {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return i
}

// mapCleanOffset 把清理后文本的字节偏移映射回原文偏移；文件末尾映射到原文末尾。
func mapCleanOffset(offs []int, cleanOff, srcLen int) int {
	if cleanOff < 0 {
		return 0
	}
	if cleanOff >= len(offs) {
		return srcLen
	}
	return offs[cleanOff]
}

// remapJSONCError 把针对清理后文本生成的 SyntaxError 行列映射回原文。
func remapJSONCError(src, cleaned string, offs []int, err error) error {
	se, ok := err.(*SyntaxError)
	if !ok || se.Line <= 0 {
		return err
	}
	cleanOff := byteOffsetAtPosition(cleaned, se.Line, se.Col)
	origOff := mapCleanOffset(offs, cleanOff, len(src))
	line, col := Position(src, int64(origOff))
	return &SyntaxError{Line: line, Col: col, Key: se.Key, Args: se.Args, Detail: se.Detail}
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
	// encoding/json 的 Unmarshal / Encoder / 流式格式器都会把字符串字面量
	// 中的非法 UTF-8 字节替换为 U+FFFD，而 json.Compact / json.Indent 只是
	// 复制字节。先统一规范化，保证是否排序 / 转义非 ASCII 时输出一致且合法。
	clean = normalizeInvalidUTF8JSONStrings(clean)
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

// normalizeInvalidUTF8JSONStrings 只处理 JSON 字符串字面量内部的非法 UTF-8
// 字节（每个非法字节替换为 U+FFFD），字符串外的内容与合法 UTF-8 原样保留。
func normalizeInvalidUTF8JSONStrings(src string) string {
	if utf8.ValidString(src) {
		return src
	}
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
		if c == '"' {
			inStr = false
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
		r, size := utf8.DecodeRuneInString(src[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteRune(utf8.RuneError)
			i++
			continue
		}
		b.WriteString(src[i : i+size])
		i += size
	}
	return b.String()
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

const (
	// QueryTimeout 是 jq 查询的默认时间预算：repeat / while / range 等无限
	// 表达式或极端回溯必须在预算内中止，不能把同步调用的界面卡死。
	QueryTimeout = 2 * time.Second
	// MaxQueryItems 是单次 jq 查询允许的最大结果条数（与正则 MaxMatches 一致）。
	MaxQueryItems = 10_000
	// MaxQueryBytes 是单次 jq 查询序列化输出的字节上限。
	MaxQueryBytes = 4 << 20
)

// Query 用 jq 表达式查询 JSON，返回格式化后的结果（多结果以换行分隔）。
// 默认带 2 秒时间预算、最多 10000 条结果与 4 MiB 输出上限。
func Query(src, expr string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), QueryTimeout)
	defer cancel()
	return QueryWithContext(ctx, src, expr)
}

// QueryWithContext 与 Query 相同，但使用调用方提供的 context 控制超时 / 取消
// （若 ctx 没有 deadline，仍会应用默认的 QueryTimeout 上限）。
func QueryWithContext(ctx context.Context, src, expr string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, QueryTimeout)
		defer cancel()
	}
	return queryWithLimits(ctx, src, expr, MaxQueryItems, MaxQueryBytes)
}

// queryWithLimits 是 QueryWithContext 的实现；拆出条数 / 字节参数便于回归测试
// 单独验证超时路径（不会被条数上限抢先截断）。
func queryWithLimits(ctx context.Context, src, expr string, maxItems, maxBytes int) (string, error) {
	timeout := func() error { return i18n.E("err.jsonx.jq_timeout") }
	if ctx.Err() != nil {
		return "", timeout()
	}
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
	iter := q.RunWithContext(ctx, v)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	count := 0
	for {
		if ctx.Err() != nil {
			return "", timeout()
		}
		out, ok := iter.Next()
		if !ok {
			break
		}
		if e, ok := out.(error); ok {
			if errors.Is(e, context.DeadlineExceeded) || errors.Is(e, context.Canceled) || ctx.Err() != nil {
				return "", timeout()
			}
			return "", i18n.E("err.jsonx.jq_run", e)
		}
		count++
		if count > maxItems {
			return "", i18n.E("err.jsonx.jq_items", maxItems)
		}
		if err := enc.Encode(out); err != nil {
			return "", i18n.E("err.jsonx.jq_encode", err)
		}
		if buf.Len() > maxBytes {
			return "", i18n.E("err.jsonx.jq_bytes", float64(maxBytes)/(1<<20))
		}
	}
	if count == 0 {
		return "", nil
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
	return g.source(), nil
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
	// Go 的导出标识符要求首字符为 Unicode 大写字母：数字、中文（Lo）等首 rune
	// 不会被 encoding/json 当作可导出字段（会被直接忽略），统一加 X 前缀。
	first, _ := utf8.DecodeRuneInString(out)
	if !unicode.IsUpper(first) {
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
	decls   []string
	methods []string
	taken   map[string]bool
}

type goField struct {
	goName string
	key    string
	typ    string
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
	keys := sortedKeys(m)
	// 先判断本结构体是否需要生成 MarshalJSON / UnmarshalJSON，再命名字段：
	// 这两个方法名必须在字段名集合中预占，避免键名 marshalJSON / unmarshalJSON
	// 生成同名字段导致 "field and method with the same name" 编译失败。
	needJSONMethods := false
	for _, k := range keys {
		if !jsonTagUsable(k) {
			needJSONMethods = true
			break
		}
	}
	seen := map[string]bool{}
	if needJSONMethods {
		seen["MarshalJSON"] = true
		seen["UnmarshalJSON"] = true
	}
	var fields []goField
	for _, k := range keys {
		fn := fieldName(k, seen)
		typ := g.typeFor(m[k], fn)
		fields = append(fields, goField{goName: fn, key: k, typ: typ})
		switch {
		case strings.Contains(k, ","):
			// encoding/json 的 tag 语法里逗号后是选项（omitempty 等），无法表示
			// 键名中的逗号；不写会误导的 tag，改由生成的方法显式映射。
			b.WriteString("\t// JSON key " + strconv.Quote(k) + " cannot be represented in a json tag\n")
			b.WriteString("\t// (a comma starts tag options); the generated JSON methods map it explicitly.\n")
			b.WriteString("\t" + fn + " " + typ + "\n")
		case !jsonTagUsable(k):
			// 含引号 / 反斜杠 / 换行 / 反引号 / 撇号等字符：把整个 tag 内容按 Go
			// 字符串规则转义。tag 内容本身含反引号时不能用原始字面量，改用带引号
			// 的 Go 字符串字面量（避免像 `json:"a`b"` 那样提前闭合）。
			tag := jsonTagContent(k)
			if strings.ContainsRune(tag, '`') {
				b.WriteString("\t" + fn + " " + typ + " " + strconv.Quote(tag) + "\n")
			} else {
				b.WriteString("\t" + fn + " " + typ + " `" + tag + "`\n")
			}
		default:
			b.WriteString("\t" + fn + " " + typ + " `json:\"" + k + "\"`\n")
		}
	}
	b.WriteString("}\n")
	g.decls = append([]string{b.String()}, g.decls...)
	if needJSONMethods {
		g.methods = append(g.methods, g.jsonMethods(name, fields))
	}
}

// source 拼出最终结果：有特殊 JSON 键时附带 encoding/json 导入与显式
// MarshalJSON / UnmarshalJSON 方法，保证这些键在运行时也能正确映射。
func (g *goGen) source() string {
	out := strings.Join(g.decls, "\n")
	if len(g.methods) == 0 {
		return out
	}
	return "import \"encoding/json\"\n\n" + out + "\n" + strings.Join(g.methods, "\n")
}

// jsonTagUsable 报告键名能否被 encoding/json 原样用作 json tag 的 name。
// 与标准库一致：name 不能含逗号（分隔选项），不能为空 / "-"，且只允许
// 字母、数字与标准库 isValidTag 允许的标点；反引号、引号、反斜杠、换行、
// 撇号等都会被标准库忽略，因此需要生成显式方法。
func jsonTagUsable(key string) bool {
	if key == "" || key == "-" || strings.Contains(key, ",") {
		return false
	}
	for _, c := range key {
		if strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c) {
			continue
		}
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}

// jsonTagContent 构造 tag 内容（json:"..."），其中值按 Go 字符串转义规则编码，
// 使 reflect.StructTag.Get("json") 解出的名称与原始键完全一致。
func jsonTagContent(key string) string {
	var b strings.Builder
	b.WriteString(`json:"`)
	for _, r := range key {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				writeUnicodeUnit(&b, uint16(r))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func (g *goGen) jsonMethods(name string, fields []goField) string {
	var b strings.Builder
	b.WriteString("func (x *" + name + ") UnmarshalJSON(data []byte) error {\n")
	b.WriteString("\tvar raw map[string]json.RawMessage\n")
	b.WriteString("\tif err := json.Unmarshal(data, &raw); err != nil {\n\t\treturn err\n\t}\n")
	for _, f := range fields {
		b.WriteString("\tif v, ok := raw[" + strconv.Quote(f.key) + "]; ok {\n")
		b.WriteString("\t\tif err := json.Unmarshal(v, &x." + f.goName + "); err != nil {\n\t\t\treturn err\n\t\t}\n")
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn nil\n}\n\n")
	b.WriteString("func (x " + name + ") MarshalJSON() ([]byte, error) {\n")
	b.WriteString("\treturn json.Marshal(map[string]any{\n")
	for _, f := range fields {
		b.WriteString("\t\t" + strconv.Quote(f.key) + ": x." + f.goName + ",\n")
	}
	b.WriteString("\t})\n}\n")
	return b.String()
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
