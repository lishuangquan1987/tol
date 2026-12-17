package convertx

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// ---------- JSON <-> XML ----------

func xmlName(s string) string {
	if s == "" {
		return "_"
	}
	var b strings.Builder
	for i, r := range s {
		ok := r == '_' || r == '-' || r == '.' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r > 0x7f
		if i == 0 && ((r >= '0' && r <= '9') || r == '-' || r == '.') {
			b.WriteByte('_')
		}
		if ok {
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

func writeXMLElement(b *bytes.Buffer, name string, v any, indent string, depth int) {
	name = xmlName(name)
	pad := strings.Repeat(indent, depth)
	switch x := v.(type) {
	case map[string]any:
		b.WriteString(pad + "<" + name + ">\n")
		for _, k := range orderedKeys(x) {
			writeXMLElement(b, k, x[k], indent, depth+1)
		}
		b.WriteString(pad + "</" + name + ">\n")
	case []any:
		for _, item := range x {
			writeXMLElement(b, name, item, indent, depth)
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
		if len(x) == 1 {
			k := orderedKeys(x)[0]
			writeXMLElement(&b, k, x[k], "  ", 0)
		} else {
			b.WriteString("<root>\n")
			for _, k := range orderedKeys(x) {
				writeXMLElement(&b, k, x[k], "  ", 1)
			}
			b.WriteString("</root>\n")
		}
	case []any:
		b.WriteString("<root>\n")
		for _, item := range x {
			writeXMLElement(&b, "item", item, "  ", 1)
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
	if len(t) > 1 && (t[0] == '0' || t[0] == '+' || (t[0] == '-' && len(t) > 2 && t[1] == '0')) {
		return t
	}
	if i, err := strconv.ParseInt(t, 10, 64); err == nil {
		return i
	}
	if strings.ContainsAny(t, ".eE") {
		if f, err := strconv.ParseFloat(t, 64); err == nil {
			return f
		}
	}
	return s
}

func xmlNodeValue(n *xmlNode) any {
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
		return "", i18n.E("err.convert.xml")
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
	needQuote := strings.ContainsAny(s, " \t\n\r#;\"") || strings.TrimSpace(s) != s || s[0] == '"'
	if !needQuote {
		// 形如数字 / 布尔 / null 的字符串要加引号，否则回读会被推断成其它类型。
		if _, isStr := inferScalar(s).(string); !isStr {
			return `"` + s + `"`
		}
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

func iniValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return iniQuote(x)
	case bool, int64, float64, json.Number:
		return xmlScalar(x)
	case []any:
		parts := make([]string, 0, len(x))
		for _, it := range x {
			parts = append(parts, iniValue(it))
		}
		return strings.Join(parts, ", ")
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
		b.WriteString(k + " = " + iniValue(obj[k]) + "\n")
	}
	for _, k := range sections {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("[" + k + "]\n")
		writeINISection(b, sub[k], k)
	}
}

// writeINISection 写出一个 section 的内容：标量写成 key = value，
// 更深层的对象展开成子 section（用点号连接）。
func writeINISection(b *bytes.Buffer, obj map[string]any, section string) {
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
		b.WriteString(k + " = " + iniValue(obj[k]) + "\n")
	}
	for i, k := range childSections {
		b.WriteString("\n[" + section + "." + k + "]\n")
		writeINISection(b, childObjs[i], section+"."+k)
	}
}

// JSONToINI 把 JSON 对象转成 INI：顶层标量写在文件开头，嵌套对象成为 [section]，
// 更深层的对象用 a.b 形式的子 section。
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

func unquoteINI(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		body := s[1 : len(s)-1]
		var b strings.Builder
		for i := 0; i < len(body); i++ {
			if body[i] == '\\' && i+1 < len(body) {
				i++
				switch body[i] {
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
					b.WriteByte(body[i])
				}
				continue
			}
			b.WriteByte(body[i])
		}
		return b.String(), true
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1], true
	}
	return s, false
}

func setNested(root map[string]any, section, key string, val any) {
	m := root
	if section != "" {
		for _, part := range strings.Split(section, ".") {
			next, ok := m[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				m[part] = next
			}
			m = next
		}
	}
	m[key] = val
}

// INIToJSON 把 INI 转成 JSON：无 section 的键放在顶层，每个 [section] 成为对象，
// 点号分隔的 section（a.b）还原为嵌套对象；未加引号的值推断数字 / 布尔 / null。
func INIToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.convert.empty")
	}
	root := map[string]any{}
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		i := strings.IndexAny(line, "=:")
		if i < 0 {
			return "", i18n.E("err.convert.ini_line", line)
		}
		key := strings.TrimSpace(line[:i])
		if key == "" {
			continue
		}
		raw, quoted := unquoteINI(line[i+1:])
		var val any = raw
		if !quoted {
			val = inferScalar(raw)
		}
		setNested(root, section, key, val)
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
	needQuote := strings.ContainsAny(s, " \t\n\r\"'#$\\") || strings.Contains(s, "=")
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
			return "", i18n.E("err.convert.env_nested", k)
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
