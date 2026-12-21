package convertx

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// ---------- JSON <-> XML ----------

var xmlRuneProbeCache sync.Map

type xmlRuneProbeKey struct {
	r     rune
	first bool
}

// xmlRuneAllowed 用标准库 encoding/xml 解码器判定 rune 能否作为元素名的首字符 /
// 后续字符（结果带缓存）。XMLToJSON 用同一个解码器解析，保证 JSONToXML 生成的
// 名称（例如 emoji、全角数字、零宽连接符等）不会产生无法回读的非法 XML。
func xmlRuneAllowed(r rune, first bool) bool {
	key := xmlRuneProbeKey{r: r, first: first}
	if v, ok := xmlRuneProbeCache.Load(key); ok {
		return v.(bool)
	}
	name := "a" + string(r) + "b"
	if first {
		name = string(r) + "ab"
	}
	dec := xml.NewDecoder(strings.NewReader("<" + name + "/>"))
	tok, err := dec.Token()
	allowed := false
	if err == nil {
		_, allowed = tok.(xml.StartElement)
	}
	xmlRuneProbeCache.Store(key, allowed)
	return allowed
}

func xmlName(s string) string {
	if s == "" {
		return "_"
	}
	var b strings.Builder
	first := true
	for _, r := range s {
		atStart := first
		first = false
		if r < 0x80 {
			isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
			if atStart {
				if isLetter || r == '_' {
					b.WriteRune(r)
					continue
				}
				// 数字 / '-' / '.' 等可作为后续字符：前缀 '_' 保留原名信息。
				b.WriteByte('_')
				if r == '-' || r == '.' || (r >= '0' && r <= '9') {
					b.WriteRune(r)
				}
				continue
			}
			if isLetter || r == '_' || r == '-' || r == '.' || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			} else {
				b.WriteByte('_')
			}
			continue
		}
		if atStart {
			if xmlRuneAllowed(r, true) {
				b.WriteRune(r)
				continue
			}
			b.WriteByte('_')
			if xmlRuneAllowed(r, false) {
				b.WriteRune(r)
			}
			continue
		}
		if xmlRuneAllowed(r, false) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func xmlScalar(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case json.Number:
		return x.String()
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// xmlEmptyArrayAttr 是空数组的哨兵标记：重复元素才能表达非空数组，空数组没有
// 子元素可与空字符串 / 空对象区分；带此属性的元素在 XMLToJSON 还原为 []。
const xmlEmptyArrayAttr = "tol-empty-array"

// xmlUniqueName 为同一父元素下的兄弟节点生成稳定且不重复的元素名（按
// orderedKeys 顺序追加 _2、_3…），避免 sanitize 后同名键（空 / emoji / 空格 /
// 冒号等）在 XMLToJSON 分组时被合并成数组而丢数据。
func xmlUniqueName(base string, taken map[string]bool) string {
	if !taken[base] {
		taken[base] = true
		return base
	}
	for i := 2; ; i++ {
		cand := base + "_" + strconv.Itoa(i)
		if !taken[cand] {
			taken[cand] = true
			return cand
		}
	}
}

func writeXMLElement(b *bytes.Buffer, name string, v any, indent string, depth int) {
	writeXMLElementNamed(b, xmlName(name), v, indent, depth)
}

// writeXMLElementNamed 与 writeXMLElement 相同，但 name 已 sanitize；map 子节点
// 在此分配唯一名称，数组元素保持同名以便 XMLToJSON 还原为数组。
func writeXMLElementNamed(b *bytes.Buffer, name string, v any, indent string, depth int) {
	pad := strings.Repeat(indent, depth)
	switch x := v.(type) {
	case map[string]any:
		b.WriteString(pad + "<" + name + ">\n")
		taken := map[string]bool{}
		for _, k := range orderedKeys(x) {
			childName := xmlUniqueName(xmlName(k), taken)
			writeXMLElementNamed(b, childName, x[k], indent, depth+1)
		}
		b.WriteString(pad + "</" + name + ">\n")
	case []any:
		if len(x) == 0 {
			b.WriteString(pad + "<" + name + " " + xmlEmptyArrayAttr + "=\"true\"></" + name + ">\n")
			return
		}
		for _, item := range x {
			writeXMLElementNamed(b, name, item, indent, depth)
		}
	default:
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(xmlScalar(x)))
		b.WriteString(pad + "<" + name + ">" + esc.String() + "</" + name + ">\n")
	}
}

// JSONToXML 把 JSON 转成缩进 2 空格的 XML。
// 根是单键对象时用该键作根元素，否则用 <root>；数组元素用 <item> 重复输出。
func JSONToXML(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	switch x := v.(type) {
	case map[string]any:
		keys := orderedKeys(x)
		if len(keys) == 1 {
			k := keys[0]
			// 数组值不能用单键快捷方式：writeXMLElement 会把数组展开成多个同名
			// 元素，直接输出多个根元素（非法 XML 且无法回读）。改为 <root> 包裹，
			// 与多键对象的数组处理保持一致。
			if _, isArr := x[k].([]any); !isArr {
				writeXMLElement(&b, k, x[k], "  ", 0)
				break
			}
		}
		b.WriteString("<root>\n")
		taken := map[string]bool{}
		for _, k := range keys {
			childName := xmlUniqueName(xmlName(k), taken)
			writeXMLElementNamed(&b, childName, x[k], "  ", 1)
		}
		b.WriteString("</root>\n")
	case []any:
		if len(x) == 0 {
			b.WriteString("<root " + xmlEmptyArrayAttr + "=\"true\"></root>\n")
			break
		}
		b.WriteString("<root>\n")
		for _, item := range x {
			writeXMLElementNamed(&b, "item", item, "  ", 1)
		}
		b.WriteString("</root>\n")
	default:
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(xmlScalar(x)))
		b.WriteString("<root>" + esc.String() + "</root>\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

type xmlNode struct {
	name     string
	attrs    []xml.Attr
	children []*xmlNode
	text     strings.Builder
}

func inferScalar(s string) any {
	t := strings.TrimSpace(s)
	if t == "" {
		return ""
	}
	if t == "true" {
		return true
	}
	if t == "false" {
		return false
	}
	if t == "null" {
		return nil
	}
	// 合法 JSON 数字保留原始十进制文本（json.Number），大整数 / 高精度小数
	// 在 XML / INI 往返时不会被 float64 舍入；前导 0、+1 等非 JSON 写法仍按字符串。
	if isJSONNumberText(t) {
		return json.Number(t)
	}
	return s
}

// isJSONNumberText 判断文本是否符合 JSON number 语法（不接受前导 0、+ 前缀）。
func isJSONNumberText(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	if i >= len(s) {
		return false
	}
	if s[i] == '0' {
		i++
	} else if s[i] >= '1' && s[i] <= '9' {
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	} else {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start {
			return false
		}
	}
	return i == len(s)
}

func xmlNodeValue(n *xmlNode) any {
	// 空数组哨兵：仅当元素只有这一个属性、无子节点且无文本时还原为 []。
	if len(n.attrs) == 1 && n.attrs[0].Name.Local == xmlEmptyArrayAttr && n.attrs[0].Value == "true" &&
		len(n.children) == 0 && strings.TrimSpace(n.text.String()) == "" {
		return []any{}
	}
	if len(n.attrs) == 0 && len(n.children) == 0 {
		return inferScalar(n.text.String())
	}
	m := map[string]any{}
	for _, a := range n.attrs {
		m["@"+a.Name.Local] = inferScalar(a.Value)
	}
	groups := map[string][]*xmlNode{}
	var order []string
	for _, c := range n.children {
		if _, ok := groups[c.name]; !ok {
			order = append(order, c.name)
		}
		groups[c.name] = append(groups[c.name], c)
	}
	for _, name := range order {
		cs := groups[name]
		if len(cs) == 1 {
			m[name] = xmlNodeValue(cs[0])
		} else {
			arr := make([]any, 0, len(cs))
			for _, c := range cs {
				arr = append(arr, xmlNodeValue(c))
			}
			m[name] = arr
		}
	}
	if t := strings.TrimSpace(n.text.String()); t != "" {
		m["#text"] = t
	}
	return m
}

// XMLToJSON 把 XML 转成缩进 2 空格的 JSON：属性加 @ 前缀，重复子元素转成数组，
// 带属性或子元素的文本放在 #text，无属性的纯文本按数字 / 布尔 / null 推断类型。
// 最外层元素作为单键对象输出。
func XMLToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.convert.empty")
	}
	dec := xml.NewDecoder(strings.NewReader(src))
	dec.Strict = true
	var stack []*xmlNode
	var root *xmlNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", i18n.E("err.convert.xml", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{name: t.Name.Local, attrs: append([]xml.Attr(nil), t.Attr...)}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			} else if root == nil {
				root = n
			} else {
				return "", i18n.E("err.convert.xml_multiple_root")
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}
	if root == nil {
		return "", i18n.E("err.convert.xml_no_root")
	}
	out := map[string]any{root.name: xmlNodeValue(root)}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", i18n.E("err.convert.json", err)
	}
	return string(b), nil
}

// ---------- JSON <-> INI ----------

func iniQuote(s string) string {
	if s == "" {
		return `""`
	}
	// 含空白 / 注释符 / 引号 / 分隔符 / 方括号或花括号的字符串必须加引号：
	// 方括号 / 花括号开头会被 INIToJSON 当作数组 / 对象的 JSON 字面量，注释符
	// 与分隔符会破坏行解析，引号或空白会破坏值边界。
	needQuote := strings.ContainsAny(s, " \t\n\r#;\"'=:[]{}") || strings.TrimSpace(s) != s
	needQuote = needQuote || s[0] == '"' || s[0] == '\'' || s[0] == '[' || s[0] == '{' || s[0] == '#'
	if !needQuote {
		// 形如数字 / 布尔 / null 的字符串要加引号，否则回读会被推断成其它类型。
		if _, isStr := inferScalar(s).(string); !isStr {
			return iniQuoteAlways(s)
		}
		return s
	}
	return iniQuoteAlways(s)
}

// iniQuoteAlways 强制把字符串输出为带双引号的转义形式（键 / section 段需要
// 无条件加引号时使用，避免 iniQuote 的「纯文本可省略引号」判断破坏分隔符）。
func iniQuoteAlways(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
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
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// iniKeyPlain 报告键名能否不加引号直接写出（不含分隔符 / 注释符 / 方括号 / 引号 /
// 首尾空白 / 控制字符）。
func iniKeyPlain(s string) bool {
	if s == "" || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		switch r {
		case '=', ':', ';', '#', '[', ']', '"', '\'', '\t', '\n', '\r':
			return false
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// iniKey 编码一个普通键（标量键允许包含 '.'，不会被误当 section 路径）。
func iniKey(s string) string {
	if iniKeyPlain(s) {
		return s
	}
	return iniQuote(s)
}

// iniPathSegment 编码 section 路径中的一段：含 '.' 或方括号时加引号，避免被
// 当成分隔符 / section 边界。
func iniPathSegment(s string) string {
	if iniKeyPlain(s) && !strings.Contains(s, ".") {
		return s
	}
	return iniQuoteAlways(s)
}

// iniFormatPath 把 section 路径编码成 [a.b] 形式；含特殊字符的段使用引号。
func iniFormatPath(path []string) string {
	parts := make([]string, len(path))
	for i, p := range path {
		parts[i] = iniPathSegment(p)
	}
	return strings.Join(parts, ".")
}

func iniValue(v any) string {
	switch x := v.(type) {
	case nil:
		// 用显式的 null 与空字符串区分，INIToJSON 会还原为 null。
		return "null"
	case string:
		return iniQuote(x)
	case bool, int64, float64, json.Number:
		return xmlScalar(x)
	case []any:
		// 数组写成紧凑 JSON 字面量（可含嵌套数组 / 对象 / null）；INIToJSON 对以
		// [ 或 { 开头的未加引号值用 JSON 解析器读回。字符串值若含这些字符会被
		// iniQuote 加引号，因此不会与数组字面量混淆。
		b, err := json.Marshal(x)
		if err != nil {
			return iniQuote(fmt.Sprint(x))
		}
		return string(b)
	default:
		b, _ := json.Marshal(x)
		return iniQuote(string(b))
	}
}

func writeINIObject(b *bytes.Buffer, obj map[string]any) {
	var scalars []string
	var sections []string
	sub := map[string]map[string]any{}
	for _, k := range orderedKeys(obj) {
		if m, ok := obj[k].(map[string]any); ok {
			sections = append(sections, k)
			sub[k] = m
		} else {
			scalars = append(scalars, k)
		}
	}
	for _, k := range scalars {
		b.WriteString(iniKey(k) + " = " + iniValue(obj[k]) + "\n")
	}
	for _, k := range sections {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("[" + iniFormatPath([]string{k}) + "]\n")
		writeINISection(b, sub[k], []string{k})
	}
}

// writeINISection 写出一个 section 的内容：标量写成 key = value，
// 更深层的对象展开成子 section（用点号连接）。
func writeINISection(b *bytes.Buffer, obj map[string]any, path []string) {
	var scalars []string
	var childSections []string
	var childObjs []map[string]any
	for _, k := range orderedKeys(obj) {
		if m, ok := obj[k].(map[string]any); ok {
			childSections = append(childSections, k)
			childObjs = append(childObjs, m)
			continue
		}
		scalars = append(scalars, k)
	}
	for _, k := range scalars {
		b.WriteString(iniKey(k) + " = " + iniValue(obj[k]) + "\n")
	}
	for i, k := range childSections {
		childPath := append(append([]string{}, path...), k)
		b.WriteString("\n[" + iniFormatPath(childPath) + "]\n")
		writeINISection(b, childObjs[i], childPath)
	}
}

// JSONToINI 把 JSON 对象转成 INI：顶层标量写在文件开头，嵌套对象成为 [section]，
// 更深层的对象用 a.b 形式的子 section。含 = : ; # [ ] 等特殊字符的键 / section
// 名用双引号包裹并转义；数组写成紧凑 JSON 字面量，null 写成 null。
func JSONToINI(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return "", i18n.E("err.convert.ini_object")
	}
	var b bytes.Buffer
	writeINIObject(&b, obj)
	return strings.TrimRight(b.String(), "\n"), nil
}

// splitINIQuoted 解析带引号的值并返回解码结果、是否带引号以及闭合引号之后的
// 剩余文本。双引号支持 \\ \" \n \r \t \uXXXX；单引号按字面量读到下一个单引号。
func splitINIQuoted(raw string) (val string, quoted bool, rest string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false, ""
	}
	if len(s) >= 1 && s[0] == '"' {
		// 双引号值：解析到未转义的闭合引号为止；转义规则与 iniQuote 对称。
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"':
					b.WriteByte('"')
				case '\\':
					b.WriteByte('\\')
				case 'u':
					if i+4 < len(s) {
						if v, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
							// 合并 UTF-16 代理对（如 \uD83D\uDE00 → 😀）；孤立代理
							// 由 WriteRune 规范化为 U+FFFD。
							if v >= 0xD800 && v <= 0xDBFF && i+10 < len(s) &&
								s[i+5] == '\\' && s[i+6] == 'u' {
								if lo, lerr := strconv.ParseUint(s[i+7:i+11], 16, 32); lerr == nil && lo >= 0xDC00 && lo <= 0xDFFF {
									b.WriteRune(utf16.DecodeRune(rune(v), rune(lo)))
									i += 10
									continue
								}
							}
							b.WriteRune(rune(v))
							i += 4
							continue
						}
					}
					b.WriteByte('\\')
					b.WriteByte('u')
				default:
					b.WriteByte('\\')
					b.WriteByte(s[i])
				}
				continue
			}
			if s[i] == '"' {
				return b.String(), true, s[i+1:]
			}
			b.WriteByte(s[i])
		}
		// 未闭合的双引号：按未加引号文本处理，保留原文。
		return "", false, s
	}
	if len(s) >= 1 && s[0] == '\'' {
		if j := strings.IndexByte(s[1:], '\''); j >= 0 {
			return s[1 : 1+j], true, s[2+j:]
		}
		return "", false, s
	}
	return "", false, s
}

func unquoteINI(raw string) (string, bool) {
	if v, ok, _ := splitINIQuoted(raw); ok {
		return v, true
	}
	return strings.TrimSpace(raw), false
}

// stripINIInlineComment 去掉未加引号值里的行内注释：'#' / ';' 位于值开头或
// 前面是空白时视为注释开始（与常见 INI 习惯一致；值内含的 # 不加空白不受影响）。
func stripINIInlineComment(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != '#' && s[i] != ';' {
			continue
		}
		if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' {
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}

// parseINIJSONLiteral 把以 [ / { 开头的未加引号值按 JSON 解析（数组 / 对象），
// 数字用 json.Number 保留原始写法；解析失败返回 false，继续按普通字符串处理。
func parseINIJSONLiteral(s string) (any, bool) {
	if s == "" || (s[0] != '[' && s[0] != '{') {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, false
	}
	return v, true
}

// parseINIValue 解析一个 INI 值：双引号 / 单引号字符串 → 引号内容；未加引号的
// JSON 数组 / 对象字面量 → 结构值；其余去掉行内注释后推断 null / 布尔 / 数字 / 字符串。
// 引号闭合后只允许空白或 # / ; 行内注释；出现其他尾随垃圾时返回 ok=false，由
// 调用方按「第 N 行无法解析」报错，避免静默截断值。
func parseINIValue(raw string) (any, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", true
	}
	if v, quoted, rest := splitINIQuoted(s); quoted {
		rest = strings.TrimSpace(rest)
		if rest != "" && rest[0] != '#' && rest[0] != ';' {
			return nil, false
		}
		return v, true
	}
	if v, ok := parseINIJSONLiteral(s); ok {
		return v, true
	}
	s = stripINIInlineComment(s)
	if s == "" {
		return "", true
	}
	if v, ok := parseINIJSONLiteral(s); ok {
		return v, true
	}
	return inferScalar(s), true
}

// findINISeparator 找到第一个不在引号内的 '=' / ':'，使带这些字符的引号键可解析。
func findINISeparator(line string) int {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					break
				}
				i++
			}
		case '\'':
			i++
			for i < len(line) && line[i] != '\'' {
				i++
			}
		case '=', ':':
			return i
		}
	}
	return -1
}

// findINISectionEnd 返回以 '[' 开头的 section 头对应的 ']' 下标（跳过引号内字符）。
func findINISectionEnd(line string) int {
	for i := 1; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					break
				}
				i++
			}
			continue
		}
		if c == '\'' {
			i++
			for i < len(line) && line[i] != '\'' {
				i++
			}
			continue
		}
		if c == ']' {
			return i
		}
	}
	return -1
}

// parseINISectionPath 把 section 内容按引号外的 '.' 拆段并逐段解码，
// 例如 `server.tls` → [server tls]，`"a.b"."c.d"` → [a.b c.d]。
func parseINISectionPath(content string) ([]string, bool) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, false
	}
	var parts []string
	var cur strings.Builder
	flush := func() bool {
		raw := strings.TrimSpace(cur.String())
		cur.Reset()
		if raw == "" {
			return false
		}
		p := raw
		if v, quoted, rest := splitINIQuoted(raw); quoted {
			// 引号段只允许纯引号内容；显式 "" 是合法的空 section 段（如 ["a"] 或
			// {"":{"a":1}} 的 roundtrip），不再被拒绝。
			if strings.TrimSpace(rest) != "" {
				return false
			}
			p = v
		}
		parts = append(parts, p)
		return true
	}
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c == '"' {
			start := i
			i++
			for i < len(content) {
				if content[i] == '\\' && i+1 < len(content) {
					i += 2
					continue
				}
				if content[i] == '"' {
					i++
					break
				}
				i++
			}
			cur.WriteString(content[start:i])
			i--
			continue
		}
		if c == '\'' {
			start := i
			i++
			for i < len(content) && content[i] != '\'' {
				i++
			}
			if i < len(content) {
				i++
			}
			cur.WriteString(content[start:i])
			i--
			continue
		}
		if c == '.' {
			if !flush() {
				return nil, false
			}
			continue
		}
		cur.WriteByte(c)
	}
	if !flush() {
		return nil, false
	}
	return parts, true
}

// ensureSectionPath 创建 / 定位 section 路径上的嵌套对象；若路径某段已是
// 标量（如 a=1 后又出现 [a]），返回本地化冲突错误，不再静默覆盖已有数据。
func ensureSectionPath(root map[string]any, section []string) (map[string]any, error) {
	m := root
	for idx, part := range section {
		cur, exists := m[part]
		if !exists {
			next := map[string]any{}
			m[part] = next
			m = next
			continue
		}
		next, ok := cur.(map[string]any)
		if !ok {
			return nil, i18n.E("err.convert.ini_conflict", strings.Join(section[:idx+1], "."))
		}
		m = next
	}
	return m, nil
}

// setNested 把标量键值写入对应 section；若 section 路径 / 目标键与已有标量
// 或 section 对象冲突，返回本地化错误。
func setNested(root map[string]any, section []string, key string, val any) error {
	m, err := ensureSectionPath(root, section)
	if err != nil {
		return err
	}
	target := key
	if len(section) > 0 {
		target = strings.Join(section, ".") + "." + key
	}
	if old, exists := m[key]; exists {
		if _, isMap := old.(map[string]any); isMap {
			return i18n.E("err.convert.ini_conflict", target)
		}
	}
	m[key] = val
	return nil
}

// INIToJSON 把 INI 转成 JSON：无 section 的键放在顶层，每个 [section] 成为对象，
// 点号分隔的 section（a.b）还原为嵌套对象；未加引号的值推断数字 / 布尔 / null，
// 未加引号的 JSON 数组 / 对象字面量还原为数组 / 对象；支持引号键、引号 section 段、
// 行内注释与转义字符串。
func INIToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.convert.empty")
	}
	root := map[string]any{}
	var section []string
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	for idx, line := range lines {
		lineNo := idx + 1
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := findINISectionEnd(line)
			if end < 0 {
				return "", i18n.E("err.convert.ini_line", lineNo, line)
			}
			if rest := strings.TrimSpace(line[end+1:]); rest != "" && !strings.HasPrefix(rest, "#") && !strings.HasPrefix(rest, ";") {
				return "", i18n.E("err.convert.ini_line", lineNo, line)
			}
			segs, ok := parseINISectionPath(line[1:end])
			if !ok {
				return "", i18n.E("err.convert.ini_line", lineNo, line)
			}
			// 在 section 头即建立嵌套对象：这样空 section（[a] 后无键 / 空字符串
			// section 名 ["a"]）也能回读为对象，并在此处提前发现与顶层标量的冲突。
			if _, err := ensureSectionPath(root, segs); err != nil {
				return "", err
			}
			section = segs
			continue
		}
		i := findINISeparator(line)
		if i < 0 {
			return "", i18n.E("err.convert.ini_line", lineNo, line)
		}
		rawKey := strings.TrimSpace(line[:i])
		key, quoted := unquoteINI(rawKey)
		if !quoted {
			key = rawKey
		}
		// 未加引号的空键跳过（容错）；显式引号键 "" 是合法的空字符串键，予以保留。
		if key == "" && !quoted {
			continue
		}
		val, ok := parseINIValue(line[i+1:])
		if !ok {
			return "", i18n.E("err.convert.ini_line", lineNo, line)
		}
		if err := setNested(root, section, key, val); err != nil {
			return "", err
		}
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", i18n.E("err.convert.json", err)
	}
	return string(out), nil
}

// ---------- JSON <-> .env ----------

func envQuote(s string) string {
	if s == "" {
		return `""`
	}
	needQuote := strings.ContainsAny(s, " \t\n\r\"'#$\\") || strings.Contains(s, "=") ||
		strings.TrimSpace(s) != s
	if !needQuote {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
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
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func validEnvKey(k string) bool {
	if k == "" {
		return false
	}
	for i, r := range k {
		ok := r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// JSONToENV 把扁平 JSON 对象转成 .env 文本（KEY=VALUE）；值含空格或特殊字符时加双引号。
func JSONToENV(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return "", i18n.E("err.convert.env_object")
	}
	var b strings.Builder
	for _, k := range orderedKeys(obj) {
		if !validEnvKey(k) {
			return "", i18n.E("err.convert.env_key", k)
		}
		val := obj[k]
		if _, nested := val.(map[string]any); nested {
			return "", i18n.E("err.convert.env_nested_key", k)
		}
		b.WriteString(k + "=" + envQuote(xmlScalar(val)) + "\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func parseEnvValue(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			c := s[i]
			if c == '"' {
				break
			}
			if c == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"':
					b.WriteByte('"')
				case '\\':
					b.WriteByte('\\')
				default:
					b.WriteByte('\\')
					b.WriteByte(s[i])
				}
				continue
			}
			b.WriteByte(c)
		}
		return b.String()
	}
	if s[0] == '\'' {
		if j := strings.IndexByte(s[1:], '\''); j >= 0 {
			return s[1 : 1+j]
		}
		return s[1:]
	}
	// 未加引号：行内空白后的 # 视为注释
	if i := strings.Index(s, " #"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}

// ENVToJSON 解析 .env 文本（支持注释、export 前缀、单双引号与转义）为 JSON 对象。
func ENVToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.convert.empty")
	}
	out := map[string]any{}
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		i := strings.IndexByte(line, '=')
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		if !validEnvKey(key) {
			return "", i18n.E("err.convert.env_key", key)
		}
		out[key] = parseEnvValue(line[i+1:])
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", i18n.E("err.convert.json", err)
	}
	return string(b), nil
}
