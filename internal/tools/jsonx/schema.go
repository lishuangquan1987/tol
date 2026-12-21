package jsonx

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// SchemaIssue 是一条 JSON Schema 校验失败项；Key/Args 供界面按语言渲染。
type SchemaIssue struct {
	Path string
	Key  string
	Args []any
}

// Localize 按指定语言渲染校验失败信息。
func (i SchemaIssue) Localize(l i18n.Lang) string {
	args := append([]any{i.Path}, i.Args...)
	return i18n.T(l, i.Key, args...)
}

// SchemaIssueKeys 返回校验失败信息使用的全部 i18n key（测试与文档用）。
var SchemaIssueKeys = []string{
	"schema.type", "schema.required", "schema.enum", "schema.const",
	"schema.minimum", "schema.maximum", "schema.exclusive_minimum", "schema.exclusive_maximum",
	"schema.multiple_of", "schema.min_length", "schema.max_length", "schema.pattern",
	"schema.min_items", "schema.max_items", "schema.unique_items",
	"schema.additional_properties", "schema.min_properties", "schema.max_properties",
	"schema.additional_items", "schema.one_of", "schema.any_of", "schema.not", "schema.ref",
}

const (
	// schemaMaxDepth 是文档 / 组合 schema 的最大嵌套深度。
	schemaMaxDepth = 64
	// schemaMaxSteps 是单次校验允许访问的 schema 节点 / 组合分支总步数，
	// 用于兜住共享 $ref 造成的指数级分支（即使没有形成环）。每个 schema
	// 节点只计一次（validateAny 对 map 不再重复计步）；20 万步可覆盖约 6.6 万行
	// 的常见对象数组，同时仍能在 1 秒内中止恶意指数 DAG。
	schemaMaxSteps = 200_000
	// schemaMaxNumberLen / schemaMaxNumberExp 是 json.Number 的复杂度上限：
	// big.Rat.SetString 对 1e1000000 这类大指数会构造数 MB 的整数并耗时数百毫秒，
	// 1KB 输入可放大成数十秒；超出上限的数字在校验开始前直接拒绝。
	schemaMaxNumberLen = 4096
	schemaMaxNumberExp = 4096
)

type schemaValidator struct {
	root      map[string]any
	issues    []SchemaIssue
	activeRef map[string]bool
	steps     int
	fatal     error
}

func (v *schemaValidator) add(path, key string, args ...any) {
	if v.fatal != nil {
		return
	}
	v.issues = append(v.issues, SchemaIssue{Path: path, Key: key, Args: args})
}

// step 计入一次节点 / 分支访问；超出预算时记录本地化错误并返回 false。
func (v *schemaValidator) step() bool {
	if v.fatal != nil {
		return false
	}
	v.steps++
	if v.steps > schemaMaxSteps {
		v.fatal = i18n.E("err.schema.too_complex", schemaMaxSteps)
		return false
	}
	return true
}

// tooDeep 记录超过嵌套上限的致命错误；不能静默 return，否则 anyOf / oneOf
// 等分支会因为“没有 issue”被误当成校验通过。
func (v *schemaValidator) tooDeep() {
	if v.fatal == nil {
		v.fatal = i18n.E("err.schema.too_deep", schemaMaxDepth)
	}
}

// ValidateSchema 用 JSON Schema 子集校验文档：
// type / required / properties / additionalProperties / items / additionalItems /
// enum / const / minimum / maximum / exclusiveMinimum / exclusiveMaximum /
// multipleOf / minLength / maxLength / pattern / minItems / maxItems / uniqueItems /
// minProperties / maxProperties / allOf / anyOf / oneOf / not / 本地 $ref。
// 返回文档语法/schema 错误（error），或不符合项的列表（空表示通过）。
func ValidateSchema(src, schemaSrc string) ([]SchemaIssue, error) {
	doc, err := Decode(src)
	if err != nil {
		return nil, err
	}
	rawSchema, err := Decode(schemaSrc)
	if err != nil {
		return nil, err
	}
	// 在任何 asRat / big.Rat.SetString 之前先对文档与 schema 中的数字做复杂度
	// 预检：文本过长或指数绝对值过大直接返回本地化 fatal error，保证后续精确
	// 有理数运算只运行在有界输入上（普通大整数 / 高精度小数 / 1e3 仍精确比较）。
	if hasTooComplexNumber(doc) || hasTooComplexNumber(rawSchema) {
		return nil, i18n.E("err.schema.number_too_large", schemaMaxNumberLen)
	}
	var sch map[string]any
	switch x := rawSchema.(type) {
	case map[string]any:
		sch = x
	case bool:
		if x {
			return nil, nil
		}
		return []SchemaIssue{{Path: "$", Key: "schema.not"}}, nil
	default:
		return nil, i18n.E("err.schema.root")
	}
	v := &schemaValidator{root: sch, activeRef: map[string]bool{}}
	v.validate(doc, sch, "$", 0)
	if v.fatal != nil {
		return nil, v.fatal
	}
	return v.issues, nil
}

// isIntegerNumber 用精确有理数判断 JSON 数字是否为整数（分母为 1），
// 避免 9007199254740993.5 被 float64 舍入成整数。
func isIntegerNumber(n json.Number) bool {
	r, ok := asRat(n)
	return ok && r.IsInt()
}

func typeName(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		if isIntegerNumber(x) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", v)
}

func matchesType(v any, t string) bool {
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		return ok && isIntegerNumber(n)
	}
	return false
}

// asRat 把 schema / 文档中的 json.Number 转成精确有理数。
func asRat(v any) (*big.Rat, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return nil, false
	}
	if !numberComplexityOK(n.String()) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(n.String())
	if !ok {
		return nil, false
	}
	return r, true
}

// numberComplexityOK 预检 JSON 数字文本是否在精确有理数运算的有界范围内：
// 文本长度不超过 schemaMaxNumberLen，且科学计数法指数绝对值不超过 schemaMaxNumberExp。
// 只做线性扫描，不构造 big.Int / big.Rat。
func numberComplexityOK(s string) bool {
	if len(s) > schemaMaxNumberLen {
		return false
	}
	i := strings.IndexAny(s, "eE")
	if i < 0 {
		return true
	}
	exp := s[i+1:]
	if exp == "" {
		return false
	}
	if exp[0] == '+' || exp[0] == '-' {
		exp = exp[1:]
	}
	if exp == "" {
		return false
	}
	v := 0
	for j := 0; j < len(exp); j++ {
		c := exp[j]
		if c < '0' || c > '9' {
			return false
		}
		v = v*10 + int(c-'0')
		if v > schemaMaxNumberExp {
			return false
		}
	}
	return true
}

// hasTooComplexNumber 递归检查 JSON 值（对象键是字符串，无需检查）中是否有
// 超出复杂度上限的数字。
func hasTooComplexNumber(v any) bool {
	switch x := v.(type) {
	case json.Number:
		return !numberComplexityOK(x.String())
	case []any:
		for _, item := range x {
			if hasTooComplexNumber(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range x {
			if hasTooComplexNumber(item) {
				return true
			}
		}
	}
	return false
}

// numberText 保留 schema 中数字的原始十进制文本（如 9007199254740993、1.50）。
func numberText(v any) string {
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	return fmt.Sprint(v)
}

// jsonEqual 按 JSON Schema 语义比较两个值：数字用精确有理数比较（9007199254740992
// 与 9007199254740993 不相等，1 与 1.0 相等），字符串 / 容器不截断、递归比较。
func jsonEqual(a, b any) bool {
	if _, ok := a.(json.Number); ok {
		if _, ok := b.(json.Number); !ok {
			return false
		}
	} else if _, ok := b.(json.Number); ok {
		return false
	}
	return canonicalKey(a) == canonicalKey(b)
}

// numberKey 把 JSON 数字转成精确、可比较的规范键；无法解析时退回原始写法。
func numberKey(s string) string {
	if !numberComplexityOK(s) {
		return "raw:" + s
	}
	if r, ok := new(big.Rat).SetString(s); ok {
		return r.RatString()
	}
	return "raw:" + s
}

// writeCanonical 把任意 JSON 值写成无截断的规范字符串，供相等性 / 去重判断。
func writeCanonical(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		raw, _ := json.Marshal(x)
		b.WriteString(string(raw))
	case json.Number:
		b.WriteString("N(")
		b.WriteString(numberKey(x.String()))
		b.WriteByte(')')
	case []any:
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonical(b, item)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			raw, _ := json.Marshal(k)
			b.WriteString(string(raw))
			b.WriteByte(':')
			writeCanonical(b, x[k])
		}
		b.WriteByte('}')
	default:
		raw, _ := json.Marshal(x)
		b.Write(raw)
	}
}

func canonicalKey(v any) string {
	var b strings.Builder
	writeCanonical(&b, v)
	return b.String()
}

// validateAny 校验任意 JSON Schema（兼容 true / false 布尔 schema）。
func (v *schemaValidator) validateAny(doc any, sch any, path string, depth int) {
	if depth > schemaMaxDepth {
		v.tooDeep()
		return
	}
	switch s := sch.(type) {
	case bool:
		if !v.step() {
			return
		}
		if !s {
			v.add(path, "schema.not")
		}
	case map[string]any:
		// step 在 validate 内统一计数，避免 map schema 每次被 validateAny 与
		// validate 各扣一步导致合法的大对象数组提前耗尽预算（双计数）。
		v.validate(doc, s, path, depth)
	}
}

func (v *schemaValidator) subValidateAny(doc any, sch any, path string, depth int) []SchemaIssue {
	saved := v.issues
	v.issues = nil
	v.validateAny(doc, sch, path, depth)
	got := v.issues
	v.issues = saved
	if v.fatal != nil {
		return nil
	}
	return got
}

func flag(s map[string]any, key string) (bool, bool) {
	b, ok := s[key].(bool)
	return b, ok
}

func (v *schemaValidator) validate(doc any, sch map[string]any, path string, depth int) {
	if depth > schemaMaxDepth {
		v.tooDeep()
		return
	}
	if !v.step() {
		return
	}
	if ref, ok := sch["$ref"].(string); ok {
		// 环检测必须绑定“同一实例位置”：递归 schema 对子节点再次 $ref 同一
		// 目标是合法的（path 变化），只有同一 path 上重复进入同一目标才是
		// 不会终止的 schema 环（自环 / 互环 / allOf 等组合子重入）。
		key := canonicalRef(ref) + "\x00" + path
		if v.activeRef[key] {
			v.fatal = i18n.E("err.schema.ref_cycle", ref)
			return
		}
		target, err := v.resolveRef(ref)
		if err != nil {
			v.add(path, "schema.ref", err.Error())
		} else {
			v.activeRef[key] = true
			v.validateAny(doc, target, path, depth+1)
			delete(v.activeRef, key)
			if v.fatal != nil {
				return
			}
		}
	}

	if t, ok := sch["type"]; ok {
		var expected []string
		switch x := t.(type) {
		case string:
			expected = []string{x}
		case []any:
			for _, e := range x {
				if s, ok := e.(string); ok {
					expected = append(expected, s)
				}
			}
		}
		if len(expected) > 0 {
			matched := false
			for _, e := range expected {
				if matchesType(doc, e) {
					matched = true
					break
				}
			}
			if !matched {
				v.add(path, "schema.type", strings.Join(expected, " | "), typeName(doc))
				return
			}
		}
	}

	if c, ok := sch["const"]; ok {
		if !jsonEqual(doc, c) {
			v.add(path, "schema.const", compactValue(c))
		}
	}
	if e, ok := sch["enum"].([]any); ok {
		found := false
		for _, item := range e {
			if jsonEqual(doc, item) {
				found = true
				break
			}
		}
		if !found {
			v.add(path, "schema.enum", compactValue(e))
		}
	}

	switch x := doc.(type) {
	case string:
		n := len([]rune(x))
		nr := big.NewRat(int64(n), 1)
		if m, ok := asRat(sch["minLength"]); ok && nr.Cmp(m) < 0 {
			v.add(path, "schema.min_length", numberText(sch["minLength"]))
		}
		if m, ok := asRat(sch["maxLength"]); ok && nr.Cmp(m) > 0 {
			v.add(path, "schema.max_length", numberText(sch["maxLength"]))
		}
		if p, ok := sch["pattern"].(string); ok {
			if re, err := regexp.Compile(p); err == nil && !re.MatchString(x) {
				v.add(path, "schema.pattern", p)
			}
		}
	case json.Number:
		xr, ok := asRat(x)
		if !ok {
			break
		}
		if m, ok := asRat(sch["minimum"]); ok && xr.Cmp(m) < 0 {
			v.add(path, "schema.minimum", numberText(sch["minimum"]))
		}
		if m, ok := asRat(sch["maximum"]); ok && xr.Cmp(m) > 0 {
			v.add(path, "schema.maximum", numberText(sch["maximum"]))
		}
		if m, ok := asRat(sch["exclusiveMinimum"]); ok && xr.Cmp(m) <= 0 {
			v.add(path, "schema.exclusive_minimum", numberText(sch["exclusiveMinimum"]))
		}
		if m, ok := asRat(sch["exclusiveMaximum"]); ok && xr.Cmp(m) >= 0 {
			v.add(path, "schema.exclusive_maximum", numberText(sch["exclusiveMaximum"]))
		}
		if m, ok := asRat(sch["multipleOf"]); ok && m.Sign() > 0 {
			q := new(big.Rat).Quo(xr, m)
			if !q.IsInt() {
				v.add(path, "schema.multiple_of", numberText(sch["multipleOf"]))
			}
		}
	case []any:
		nr := big.NewRat(int64(len(x)), 1)
		if m, ok := asRat(sch["minItems"]); ok && nr.Cmp(m) < 0 {
			v.add(path, "schema.min_items", numberText(sch["minItems"]))
		}
		if m, ok := asRat(sch["maxItems"]); ok && nr.Cmp(m) > 0 {
			v.add(path, "schema.max_items", numberText(sch["maxItems"]))
		}
		if uniq, _ := flag(sch, "uniqueItems"); uniq {
			seen := map[string]bool{}
			for _, item := range x {
				k := canonicalKey(item)
				if seen[k] {
					v.add(path, "schema.unique_items", compactValue(item))
					break
				}
				seen[k] = true
			}
		}
		switch items := sch["items"].(type) {
		case bool:
			for i, item := range x {
				v.validateAny(item, items, pathIndex(path, i), depth+1)
			}
		case map[string]any:
			for i, item := range x {
				v.validate(item, items, pathIndex(path, i), depth+1)
			}
		case []any:
			for i, item := range x {
				if i < len(items) {
					v.validateAny(item, items[i], pathIndex(path, i), depth+1)
					continue
				}
				if extra, ok := sch["additionalItems"]; ok {
					switch extra := extra.(type) {
					case bool:
						if !extra {
							v.add(pathIndex(path, i), "schema.additional_items", strconv.Itoa(i))
						}
					default:
						v.validateAny(item, extra, pathIndex(path, i), depth+1)
					}
				}
			}
		}
	case map[string]any:
		nr := big.NewRat(int64(len(x)), 1)
		if m, ok := asRat(sch["minProperties"]); ok && nr.Cmp(m) < 0 {
			v.add(path, "schema.min_properties", numberText(sch["minProperties"]))
		}
		if m, ok := asRat(sch["maxProperties"]); ok && nr.Cmp(m) > 0 {
			v.add(path, "schema.max_properties", numberText(sch["maxProperties"]))
		}
		props, _ := sch["properties"].(map[string]any)
		if req, ok := sch["required"].([]any); ok {
			for _, r := range req {
				name, ok := r.(string)
				if !ok {
					continue
				}
				if _, present := x[name]; !present {
					v.add(path, "schema.required", name)
				}
			}
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if ps, defined := props[k]; defined {
				v.validateAny(x[k], ps, pathKey(path, k), depth+1)
				continue
			}
			switch extra := sch["additionalProperties"].(type) {
			case bool:
				if !extra {
					v.add(path, "schema.additional_properties", k)
				}
			default:
				if extra != nil {
					v.validateAny(x[k], extra, pathKey(path, k), depth+1)
				}
			}
		}
	}

	if all, ok := sch["allOf"].([]any); ok {
		for _, s := range all {
			v.validateAny(doc, s, path, depth+1)
			if v.fatal != nil {
				return
			}
		}
	}
	if anyList, ok := sch["anyOf"].([]any); ok {
		passed := false
		for _, s := range anyList {
			got := v.subValidateAny(doc, s, path, depth+1)
			if v.fatal != nil {
				return
			}
			if len(got) == 0 {
				passed = true
				break
			}
		}
		if !passed {
			v.add(path, "schema.any_of")
		}
	}
	if oneList, ok := sch["oneOf"].([]any); ok {
		count := 0
		for _, s := range oneList {
			got := v.subValidateAny(doc, s, path, depth+1)
			if v.fatal != nil {
				return
			}
			if len(got) == 0 {
				count++
			}
		}
		if count != 1 {
			v.add(path, "schema.one_of", count)
		}
	}
	if notSch, ok := sch["not"]; ok {
		got := v.subValidateAny(doc, notSch, path, depth+1)
		if v.fatal != nil {
			return
		}
		if len(got) == 0 {
			v.add(path, "schema.not")
		}
	}
}

// canonicalRef 把等价的根引用写法归一化，便于环检测。
func canonicalRef(ref string) string {
	if ref == "#" || ref == "#/" {
		return "#"
	}
	return ref
}

func (v *schemaValidator) resolveRef(ref string) (any, error) {
	if !strings.HasPrefix(ref, "#") {
		return nil, fmt.Errorf("unsupported $ref %q", ref)
	}
	frag := strings.TrimPrefix(ref, "#")
	if frag == "" || frag == "/" {
		return v.root, nil
	}
	if !strings.HasPrefix(frag, "/") {
		return nil, fmt.Errorf("invalid $ref %q", ref)
	}
	var cur any = v.root
	for _, part := range strings.Split(frag[1:], "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, fmt.Errorf("unresolved $ref %q", ref)
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(node) {
				return nil, fmt.Errorf("unresolved $ref %q", ref)
			}
			cur = node[i]
		default:
			return nil, fmt.Errorf("unresolved $ref %q", ref)
		}
	}
	return cur, nil
}
