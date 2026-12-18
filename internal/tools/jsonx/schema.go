package jsonx

import (
	"encoding/json"
	"fmt"
	"math"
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
	"schema.one_of", "schema.any_of", "schema.not", "schema.ref",
}

type schemaValidator struct {
	root   map[string]any
	issues []SchemaIssue
}

func (v *schemaValidator) add(path, key string, args ...any) {
	v.issues = append(v.issues, SchemaIssue{Path: path, Key: key, Args: args})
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
	v := &schemaValidator{root: sch}
	v.validate(doc, sch, "$", 0)
	return v.issues, nil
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
		if _, err := x.Int64(); err == nil {
			return "integer"
		}
		if f, err := x.Float64(); err == nil && math.Trunc(f) == f {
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
		if !ok {
			return false
		}
		if _, err := n.Int64(); err == nil {
			return true
		}
		f, err := n.Float64()
		return err == nil && math.Trunc(f) == f
	}
	return false
}

func asFloat(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	if err != nil {
		return 0, false
	}
	return f, true
}

func jsonEqual(a, b any) bool {
	an, aNum := a.(json.Number)
	bn, bNum := b.(json.Number)
	if aNum && bNum {
		af, err1 := an.Float64()
		bf, err2 := bn.Float64()
		if err1 == nil && err2 == nil {
			return af == bf
		}
		return an.String() == bn.String()
	}
	return compactValue(a) == compactValue(b)
}

func flag(s map[string]any, key string) (bool, bool) {
	b, ok := s[key].(bool)
	return b, ok
}

func (v *schemaValidator) validate(doc any, sch map[string]any, path string, depth int) {
	if depth > 64 {
		return
	}
	if ref, ok := sch["$ref"].(string); ok {
		target, err := v.resolveRef(ref)
		if err != nil {
			v.add(path, "schema.ref", err.Error())
		} else {
			switch t := target.(type) {
			case map[string]any:
				v.validate(doc, t, path, depth+1)
			case bool:
				if !t {
					v.add(path, "schema.not")
				}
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
		if f, ok := asFloat(sch["minLength"]); ok && float64(n) < f {
			v.add(path, "schema.min_length", strconv.FormatFloat(f, 'f', -1, 64))
		}
		if f, ok := asFloat(sch["maxLength"]); ok && float64(n) > f {
			v.add(path, "schema.max_length", strconv.FormatFloat(f, 'f', -1, 64))
		}
		if p, ok := sch["pattern"].(string); ok {
			if re, err := regexp.Compile(p); err == nil && !re.MatchString(x) {
				v.add(path, "schema.pattern", p)
			}
		}
	case json.Number:
		f, _ := x.Float64()
		fmtNum := func(v any) string {
			if n, ok := asFloat(v); ok {
				return strconv.FormatFloat(n, 'f', -1, 64)
			}
			return fmt.Sprint(v)
		}
		if m, ok := asFloat(sch["minimum"]); ok && f < m {
			v.add(path, "schema.minimum", fmtNum(sch["minimum"]))
		}
		if m, ok := asFloat(sch["maximum"]); ok && f > m {
			v.add(path, "schema.maximum", fmtNum(sch["maximum"]))
		}
		if m, ok := asFloat(sch["exclusiveMinimum"]); ok && f <= m {
			v.add(path, "schema.exclusive_minimum", fmtNum(sch["exclusiveMinimum"]))
		}
		if m, ok := asFloat(sch["exclusiveMaximum"]); ok && f >= m {
			v.add(path, "schema.exclusive_maximum", fmtNum(sch["exclusiveMaximum"]))
		}
		if m, ok := asFloat(sch["multipleOf"]); ok && m > 0 {
			q := f / m
			if math.Abs(q-math.Round(q)) > 1e-9 {
				v.add(path, "schema.multiple_of", fmtNum(sch["multipleOf"]))
			}
		}
	case []any:
		if f, ok := asFloat(sch["minItems"]); ok && float64(len(x)) < f {
			v.add(path, "schema.min_items", strconv.FormatFloat(f, 'f', -1, 64))
		}
		if f, ok := asFloat(sch["maxItems"]); ok && float64(len(x)) > f {
			v.add(path, "schema.max_items", strconv.FormatFloat(f, 'f', -1, 64))
		}
		if uniq, _ := flag(sch, "uniqueItems"); uniq {
			seen := map[string]bool{}
			for i, item := range x {
				k := compactValue(item)
				if seen[k] {
					v.add(path, "schema.unique_items", compactValue(item))
					break
				}
				seen[k] = true
				_ = i
			}
		}
		switch items := sch["items"].(type) {
		case map[string]any:
			for i, item := range x {
				v.validate(item, items, pathIndex(path, i), depth+1)
			}
		case []any:
			for i, item := range x {
				if i < len(items) {
					if s, ok := items[i].(map[string]any); ok {
						v.validate(item, s, pathIndex(path, i), depth+1)
					}
					continue
				}
				switch extra := sch["additionalItems"].(type) {
				case bool:
					if !extra {
						v.add(pathIndex(path, i), "schema.additional_properties", strconv.Itoa(i))
					}
				case map[string]any:
					v.validate(item, extra, pathIndex(path, i), depth+1)
				}
			}
		}
	case map[string]any:
		if f, ok := asFloat(sch["minProperties"]); ok && float64(len(x)) < f {
			v.add(path, "schema.min_properties", strconv.FormatFloat(f, 'f', -1, 64))
		}
		if f, ok := asFloat(sch["maxProperties"]); ok && float64(len(x)) > f {
			v.add(path, "schema.max_properties", strconv.FormatFloat(f, 'f', -1, 64))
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
			if ps, ok := props[k].(map[string]any); ok {
				v.validate(x[k], ps, pathKey(path, k), depth+1)
				continue
			}
			if _, defined := props[k]; defined {
				continue
			}
			switch extra := sch["additionalProperties"].(type) {
			case bool:
				if !extra {
					v.add(path, "schema.additional_properties", k)
				}
			case map[string]any:
				v.validate(x[k], extra, pathKey(path, k), depth+1)
			}
		}
	}

	if all, ok := sch["allOf"].([]any); ok {
		for _, s := range all {
			if m, ok := s.(map[string]any); ok {
				v.validate(doc, m, path, depth+1)
			}
		}
	}
	if anyList, ok := sch["anyOf"].([]any); ok {
		passed := false
		for _, s := range anyList {
			m, ok := s.(map[string]any)
			if !ok {
				continue
			}
			if len(v.subValidate(doc, m, path, depth+1)) == 0 {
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
			m, ok := s.(map[string]any)
			if !ok {
				continue
			}
			if len(v.subValidate(doc, m, path, depth+1)) == 0 {
				count++
			}
		}
		if count != 1 {
			v.add(path, "schema.one_of", count)
		}
	}
	if notSch, ok := sch["not"].(map[string]any); ok {
		if len(v.subValidate(doc, notSch, path, depth+1)) == 0 {
			v.add(path, "schema.not")
		}
	}
}

func (v *schemaValidator) subValidate(doc any, sch map[string]any, path string, depth int) []SchemaIssue {
	tmp := &schemaValidator{root: v.root}
	tmp.validate(doc, sch, path, depth)
	return tmp.issues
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
