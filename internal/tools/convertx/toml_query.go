package convertx

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
)

// ---------- JSON -> TOML ----------

func tomlKey(k string) string {
	if k == "" {
		return `""`
	}
	for _, r := range k {
		ok := r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !ok {
			return tomlString(k)
		}
	}
	return k
}

func tomlKeyPath(path []string) string {
	parts := make([]string, len(path))
	for i, p := range path {
		parts[i] = tomlKey(p)
	}
	return strings.Join(parts, ".")
}

func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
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

func tomlValue(v any) string {
	switch x := v.(type) {
	case nil:
		return `""`
	case string:
		return tomlString(x)
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case json.Number:
		return x.String()
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatFloat(x, 'f', 1, 64)
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = tomlValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		// 对象出现在数组内时无法作为值，退化为内联表（TOML 1.0 支持）。
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, tomlKey(k)+" = "+tomlValue(x[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return tomlString(fmt.Sprint(x))
	}
}

func isTableArray(v any) bool {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return false
	}
	for _, item := range arr {
		if _, ok := item.(map[string]any); !ok {
			return false
		}
	}
	return true
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func writeTOMLTable(b *strings.Builder, table map[string]any, path []string) {
	keys := sortedMapKeys(table)
	// 先写标量与普通数组，再写子表，最后写表数组（TOML 要求父表的键在子表头之前）。
	for _, k := range keys {
		v := table[k]
		if _, ok := v.(map[string]any); ok {
			continue
		}
		if isTableArray(v) {
			continue
		}
		fmt.Fprintf(b, "%s = %s\n", tomlKey(k), tomlValue(v))
	}
	for _, k := range keys {
		v, ok := table[k].(map[string]any)
		if !ok {
			continue
		}
		sub := append(append([]string{}, path...), k)
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(b, "[%s]\n", tomlKeyPath(sub))
		writeTOMLTable(b, v, sub)
	}
	for _, k := range keys {
		arr, ok := table[k].([]any)
		if !ok || !isTableArray(arr) {
			continue
		}
		sub := append(append([]string{}, path...), k)
		for _, item := range arr {
			m, _ := item.(map[string]any)
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(b, "[[%s]]\n", tomlKeyPath(sub))
			writeTOMLTable(b, m, sub)
		}
	}
}

// JSONToTOML 把 JSON 对象转为 TOML：嵌套对象写成 [a.b] 子表，对象数组写成 [[items]] 表数组。
func JSONToTOML(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return "", i18n.E("err.convert.root_object")
	}
	var b strings.Builder
	writeTOMLTable(&b, root, nil)
	return strings.TrimRight(b.String(), "\n"), nil
}

// ---------- JSON <-> query string ----------

func queryEscapeKey(k string) string {
	e := url.QueryEscape(k)
	e = strings.ReplaceAll(e, "%5B", "[")
	e = strings.ReplaceAll(e, "%5D", "]")
	return e
}

func flattenQuery(v any, prefix string, parts *[]string) {
	switch x := v.(type) {
	case map[string]any:
		keys := sortedMapKeys(x)
		if len(keys) == 0 && prefix != "" {
			*parts = append(*parts, queryEscapeKey(prefix)+"=")
			return
		}
		for _, k := range keys {
			next := k
			if prefix != "" {
				next = prefix + "[" + k + "]"
			}
			flattenQuery(x[k], next, parts)
		}
	case []any:
		if len(x) == 0 && prefix != "" {
			*parts = append(*parts, queryEscapeKey(prefix)+"=")
			return
		}
		for i, item := range x {
			flattenQuery(item, fmt.Sprintf("%s[%d]", prefix, i), parts)
		}
	default:
		val := ""
		switch s := x.(type) {
		case nil:
			val = ""
		case string:
			val = s
		case bool:
			val = strconv.FormatBool(s)
		default:
			val = fmt.Sprint(s)
		}
		*parts = append(*parts, queryEscapeKey(prefix)+"="+url.QueryEscape(val))
	}
}

// JSONToQuery 把 JSON 对象展开为 query string：嵌套对象为 a[b]=1，数组为 a[0]=x。
func JSONToQuery(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return "", i18n.E("err.convert.root_object")
	}
	var parts []string
	flattenQuery(root, "", &parts)
	return strings.Join(parts, "&"), nil
}

type queryNode struct {
	m     map[string]*queryNode
	a     map[int]*queryNode
	leaf  string
	isSet bool
	list  []string
}

// maxQueryArrayIndex 是 query 数组下标硬上限：避免 a[999999999] 构造十亿长度
// 的切片导致 OOM；a[0]..a[100000] 仍可正常解析（结果含 100001 个槽位）。
const maxQueryArrayIndex = 100_000

func (n *queryNode) childMapKey(k string) *queryNode {
	if n.m == nil {
		n.m = map[string]*queryNode{}
	}
	c, ok := n.m[k]
	if !ok {
		c = &queryNode{}
		n.m[k] = c
	}
	return c
}

func (n *queryNode) childIndex(i int) *queryNode {
	if n.a == nil {
		n.a = map[int]*queryNode{}
	}
	c, ok := n.a[i]
	if !ok {
		c = &queryNode{}
		n.a[i] = c
	}
	return c
}

type queryToken struct {
	key       string
	bracketed bool
}

// queryIndexToken 报告一个 token 是否表示数组下标：只有来自方括号的 token 才
// 参与数组判定（顶层 base 键即使全是数字也保持对象键，如 0=x → {"0":"x"}）。
func queryIndexToken(tok queryToken) (int, bool) {
	if !tok.bracketed {
		return 0, false
	}
	idx, err := strconv.Atoi(tok.key)
	if err != nil || idx < 0 {
		return 0, false
	}
	return idx, true
}

// set 把一对 query 键值写入节点树。同一节点混用对象键、数组下标或标量值会
// 静默丢数据（value 只能返回其中一种），因此显式返回本地化错误；数组下标
// 超过 maxQueryArrayIndex 也直接报错，不分配超大切片。
func (n *queryNode) set(tokens []queryToken, val, path string) error {
	if len(tokens) == 0 {
		if len(n.m) > 0 || len(n.a) > 0 {
			return i18n.E("err.convert.query_mixed", path)
		}
		if n.isSet || len(n.list) > 0 {
			if len(n.list) == 0 {
				n.list = []string{n.leaf}
			}
			n.list = append(n.list, val)
			return nil
		}
		n.leaf = val
		n.isSet = true
		return nil
	}
	tok := tokens[0]
	rest := tokens[1:]
	// 数值下标作用于任意深度（包括最后一个 token）：a[0]=x 必须生成 {"a":["x"]}，
	// a[0][b]=x 生成 {"a":[{"b":"x"}]}，而 a[b]=x 仍是对象键。
	if idx, ok := queryIndexToken(tok); ok {
		if idx > maxQueryArrayIndex {
			return i18n.E("err.convert.query_index", idx, maxQueryArrayIndex)
		}
		if len(n.m) > 0 || n.isSet || len(n.list) > 0 {
			return i18n.E("err.convert.query_mixed", path)
		}
		return n.childIndex(idx).set(rest, val, path+"["+tok.key+"]")
	}
	if len(n.a) > 0 || n.isSet || len(n.list) > 0 {
		return i18n.E("err.convert.query_mixed", path)
	}
	nextPath := tok.key
	if path != "" {
		if tok.bracketed {
			nextPath = path + "[" + tok.key + "]"
		} else {
			nextPath = path + "." + tok.key
		}
	}
	return n.childMapKey(tok.key).set(rest, val, nextPath)
}

func (n *queryNode) value() any {
	if len(n.list) > 0 {
		out := make([]any, len(n.list))
		for i, s := range n.list {
			out[i] = s
		}
		return out
	}
	if len(n.a) > 0 {
		maxIdx := 0
		for i := range n.a {
			if i > maxIdx {
				maxIdx = i
			}
		}
		out := make([]any, maxIdx+1)
		for i, c := range n.a {
			out[i] = c.value()
		}
		return out
	}
	if len(n.m) > 0 {
		out := make(map[string]any, len(n.m))
		for k, c := range n.m {
			out[k] = c.value()
		}
		return out
	}
	if n.isSet {
		return n.leaf
	}
	return ""
}

func splitQueryKeyTokens(key string) []queryToken {
	base := key
	var brackets []string
	for {
		i := strings.IndexByte(base, '[')
		if i < 0 {
			break
		}
		j := strings.IndexByte(base[i:], ']')
		if j < 0 {
			break
		}
		brackets = append(brackets, base[i+1:i+j])
		base = base[:i] + base[i+j+1:]
	}
	tokens := []queryToken{{key: base}}
	for _, b := range brackets {
		tokens = append(tokens, queryToken{key: b, bracketed: true})
	}
	return tokens
}

// QueryToJSON 把 query string（或完整 URL）解析为格式化 JSON：
// a[b]=1 成为嵌套对象，a[0]=x / a[0][b]=x 成为数组（含嵌套数组），重复的顶层键合并为数组。
func QueryToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.escape.empty")
	}
	_, pairs := escape.ParseQueryParams(src)
	if len(pairs) == 0 {
		return "", i18n.E("err.convert.query")
	}
	root := &queryNode{}
	for _, p := range pairs {
		if p.Key == "" {
			continue
		}
		if err := root.set(splitQueryKeyTokens(p.Key), p.Value, ""); err != nil {
			return "", err
		}
	}
	v := root.value()
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", i18n.E("err.convert.json", err)
	}
	return string(out), nil
}
