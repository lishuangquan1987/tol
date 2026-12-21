package convertx

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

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

// maxQueryArraySlots 是整棵 query 树累计数组槽位上限（各数组节点 maxIdx+1 之和）：
// 单个 a[100000] 占 100001 槽位仍合法；两个 100000 级大下标组合（≥200004 槽位）
// 起即超出预算，20 组稀疏二维大下标（a[0..19][100000]，约 200 万槽位 / 数十 MB
// 输出）在 value()/分配前统一预检拒绝。
const maxQueryArraySlots = 200_000

const (
	// maxQueryDepth 是 query 键的方括号嵌套段数上限（不含顶层 base 键）：深层数组
	// 会让每个 null 槽位的缩进按 2*depth 空格膨胀，100 层 + [99999] 可放大到 21MB 输出。
	maxQueryDepth = 64
	// maxQueryOutputBytes 是格式化 JSON 输出（两空格缩进、同 json.MarshalIndent）的
	// 字节预算：在 value() / json.MarshalIndent 分配前用只读遍历估算并拒绝超限结果。
	maxQueryOutputBytes = 8 << 20
)

func queryTooLargeErr() error {
	return i18n.E("err.convert.query_too_large", maxQueryDepth, float64(maxQueryOutputBytes)/(1<<20))
}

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

// queryIndexToken 报告一个 token 是否表示数组下标：
//   - 只有来自方括号的 token 才参与数组判定（顶层 base 键即使全是数字也保持
//     对象键，如 0=x → {"0":"x"}）；
//   - 方括号内为空或含非 ASCII 数字字符（如 abc、-1、1a、+1）时保持对象键；
//   - 纯 ASCII 数字（允许任意前导零）为数组下标；解析溢出或超过
//     maxQueryArrayIndex 一律返回 err.convert.query_index（参数保留原始下标文本，
//     因此在 wasm32 上 3000000000 或任意超长数字都不会溢出成对象键）。
func queryIndexToken(tok queryToken) (int, bool, error) {
	if !tok.bracketed || tok.key == "" {
		return 0, false, nil
	}
	for i := 0; i < len(tok.key); i++ {
		if tok.key[i] < '0' || tok.key[i] > '9' {
			return 0, false, nil
		}
	}
	digits := strings.TrimLeft(tok.key, "0")
	if digits == "" {
		return 0, true, nil
	}
	// 先比较有效位数再解析：超长数字 / 32 位 int 平台上的 3000000000 都不会
	// 因 Atoi 溢出而退化成对象键。
	if len(digits) > len(strconv.Itoa(maxQueryArrayIndex)) {
		return 0, true, i18n.E("err.convert.query_index", tok.key, maxQueryArrayIndex)
	}
	idx, err := strconv.Atoi(digits)
	if err != nil || idx > maxQueryArrayIndex {
		return 0, true, i18n.E("err.convert.query_index", tok.key, maxQueryArrayIndex)
	}
	return idx, true, nil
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
	if idx, isIndex, err := queryIndexToken(tok); err != nil {
		return err
	} else if isIndex {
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

// queryArraySlots 递归统计 value() 将分配的数组槽位总数（每个数组节点
// maxIdx+1 之和）；只读遍历、不分配大切片。超过 limit 时立即返回 false。
func (n *queryNode) queryArraySlots(limit int) (int, bool) {
	total := 0
	var walk func(*queryNode) bool
	walk = func(node *queryNode) bool {
		if len(node.a) > 0 {
			maxIdx := 0
			for i := range node.a {
				if i > maxIdx {
					maxIdx = i
				}
			}
			slots := maxIdx + 1
			if slots > limit-total {
				return false
			}
			total += slots
			for _, c := range node.a {
				if !walk(c) {
					return false
				}
			}
		}
		for _, c := range node.m {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	if !walk(n) {
		return 0, false
	}
	return total, true
}

// jsonPrettyStringBytes 返回字符串在 json.MarshalIndent（SetEscapeHTML 默认开启、
// 两空格缩进）中编码后的字节数（含两端引号），不在堆上构造转义结果。
// 规则与 encoding/json 对齐（Go 1.27）：
//   - 引号 / 反斜杠 / \b \f \n \r \t 输出短转义，2 字节；
//   - 其余控制字符（<0x20）、< > &、U+2028/U+2029 输出 \uXXXX，6 字节；
//   - 非法 UTF-8 字节替换为 U+FFFD（原样 UTF-8 3 字节），每个非法字节 3 字节；
//   - 其余按原 UTF-8 字节数输出。
func jsonPrettyStringBytes(s string) int64 {
	n := int64(2) // 两端引号
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			n += 3 // U+FFFD 的 UTF-8 编码（EF BF BD）
			i++
			continue
		}
		switch r {
		case '\\', '"', '\b', '\f', '\n', '\r', '\t':
			n += 2
		case '<', '>', '&', '\u2028', '\u2029':
			n += 6
		default:
			if r < 0x20 {
				n += 6
			} else {
				n += int64(size)
			}
		}
		i += size
	}
	return n
}

func addQueryEstimate(total, add, limit int64) (int64, bool) {
	if add < 0 || total > limit-add {
		return 0, false
	}
	return total + add, true
}

// estimateJSONBytes 估算该节点在 json.MarshalIndent(v, "", "  ") 中的格式化字节数。
// level 是当前值所在缩进层级（根为 0）：数组 / 对象的内容行再缩进一级，元素 / 键
// 前的缩进为 2*(level+1) 空格，收尾括号缩进为 2*level 空格。覆盖 nil 槽位
// （"null"）、key / 字符串转义、list、map 与各层节点缩进；只读遍历，不分配结果。
func (n *queryNode) estimateJSONBytes(level int, limit int64) (int64, bool) {
	if level > maxQueryDepth+1 {
		return 0, false
	}
	indentUnit := int64(2 * (level + 1))
	switch {
	case len(n.list) > 0:
		// 数组：2 括号 + (n+1) 换行 + (n-1) 逗号 + n 行内容缩进 + 收尾括号缩进 + 元素。
		elems := int64(len(n.list))
		base := int64(2) + (elems + 1) + (elems - 1) + elems*indentUnit + int64(2*level)
		total, ok := addQueryEstimate(0, base, limit)
		if !ok {
			return 0, false
		}
		for _, s := range n.list {
			total, ok = addQueryEstimate(total, jsonPrettyStringBytes(s), limit)
			if !ok {
				return 0, false
			}
		}
		return total, true
	case len(n.a) > 0:
		maxIdx := 0
		for i := range n.a {
			if i > maxIdx {
				maxIdx = i
			}
		}
		elems := int64(maxIdx + 1)
		missing := elems - int64(len(n.a))
		// 每个缺失槽位输出 null（4 字节），缩进已计入每个元素的 indentUnit。
		base := int64(2) + (elems + 1) + (elems - 1) + elems*indentUnit + int64(2*level)
		total, ok := addQueryEstimate(0, base, limit)
		if !ok {
			return 0, false
		}
		total, ok = addQueryEstimate(total, missing*4, limit)
		if !ok {
			return 0, false
		}
		for _, c := range n.a {
			v, ok := c.estimateJSONBytes(level+1, limit)
			if !ok {
				return 0, false
			}
			total, ok = addQueryEstimate(total, v, limit)
			if !ok {
				return 0, false
			}
		}
		return total, true
	case len(n.m) > 0:
		// 对象：2 括号 + (k+1) 换行 + (k-1) 逗号 + k 行内容缩进 + 收尾括号缩进
		// + Σ(key 编码 + ": " 2 字节 + 子值)。
		k := int64(len(n.m))
		base := int64(2) + (k + 1) + (k - 1) + k*indentUnit + int64(2*level)
		total, ok := addQueryEstimate(0, base, limit)
		if !ok {
			return 0, false
		}
		for key, c := range n.m {
			total, ok = addQueryEstimate(total, jsonPrettyStringBytes(key), limit)
			if !ok {
				return 0, false
			}
			total, ok = addQueryEstimate(total, 2, limit) // ": "
			if !ok {
				return 0, false
			}
			v, ok := c.estimateJSONBytes(level+1, limit)
			if !ok {
				return 0, false
			}
			total, ok = addQueryEstimate(total, v, limit)
			if !ok {
				return 0, false
			}
		}
		return total, true
	case n.isSet:
		return jsonPrettyStringBytes(n.leaf), true
	default:
		// value() 对空节点返回 ""，JSON 编码为 ""（2 字节）。
		return jsonPrettyStringBytes(""), true
	}
}

// queryOutputEstimate 是只读预检入口：估算整棵 query 树的格式化输出字节数；
// 超过 limit 时返回 false（不分配 value() 切片 / 不执行 json.MarshalIndent）。
func (n *queryNode) queryOutputEstimate(limit int64) (int64, bool) {
	if limit <= 0 {
		return 0, false
	}
	return n.estimateJSONBytes(0, limit)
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
		tokens := splitQueryKeyTokens(p.Key)
		// 方括号嵌套段数（不含顶层 base 键）超过 64 直接拒绝：深层数组会让每个
		// null 槽位的缩进按 2*depth 空格放大，必须在建树 / 分配前拦住。
		if len(tokens)-1 > maxQueryDepth {
			return "", queryTooLargeErr()
		}
		if err := root.set(tokens, p.Value, ""); err != nil {
			return "", err
		}
	}
	// 在 value() / json.MarshalIndent 分配任何数组切片之前，先对整棵树累计数组
	// 槽位做预算预检；多个稀疏大下标的组合在分配前快速返回本地化错误。
	if _, ok := root.queryArraySlots(maxQueryArraySlots); !ok {
		return "", i18n.E("err.convert.query_slots", maxQueryArraySlots)
	}
	// 在 value() / json.MarshalIndent 分配前再做格式化输出字节估算：覆盖 nil 槽位
	// 的 2*depth 缩进、key / 字符串转义、list / map / 节点缩进；深层稀疏输出超限
	// 不再只靠槽位计数兜底。
	if _, ok := root.queryOutputEstimate(maxQueryOutputBytes); !ok {
		return "", queryTooLargeErr()
	}
	v := root.value()
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", i18n.E("err.convert.json", err)
	}
	// 估算与实际编码保持同一口径；这里再兜底一次，任何估算偏差都不会返回超限结果。
	if len(out) > maxQueryOutputBytes {
		return "", queryTooLargeErr()
	}
	return string(out), nil
}
