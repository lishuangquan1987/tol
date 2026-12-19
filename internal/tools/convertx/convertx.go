// Package convertx 提供 JSON ↔ YAML / CSV 与 JSON → SQL INSERT 转换。
package convertx

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func decodeJSON(src string) (any, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return nil, i18n.E("err.convert.empty")
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, i18n.E("err.convert.json", err)
	}
	// 只允许一个完整 JSON 值：拒绝尾随内容，避免 {"a":1} garbage 被静默接受。
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, i18n.E("err.convert.trailing")
		}
		return nil, i18n.E("err.convert.json", err)
	}
	return v, nil
}

// yamlNode 把 JSON 值构造为 yaml.Node：json.Number 保留原始十进制写法并标记为
// !!int / !!float，避免先转 float64 丢精度或被 yaml.Marshal 当成字符串加引号。
func yamlNode(v any) *yaml.Node {
	switch x := v.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case string:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: x}
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(x)}
	case json.Number:
		tag := "!!float"
		if !strings.ContainsAny(x.String(), ".eE") {
			tag = "!!int"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: x.String()}
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range x {
			n.Content = append(n.Content, yamlNode(item))
		}
		return n
	case map[string]any:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, k := range orderedKeys(x) {
			n.Content = append(n.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k},
				yamlNode(x[k]),
			)
		}
		return n
	default:
		var n yaml.Node
		if err := n.Encode(v); err != nil {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: fmt.Sprint(v)}
		}
		return &n
	}
}

// JSONToYAML 把 JSON 转为 YAML（保留大整数 / 高精度小数的原始写法）。
func JSONToYAML(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	b, err := yaml.Marshal(yamlNode(v))
	if err != nil {
		return "", i18n.E("err.convert.yaml", err)
	}
	return string(bytes.TrimRight(b, "\n")), nil
}

// YAMLToJSON 把 YAML 转为格式化 JSON。
func YAMLToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.convert.empty")
	}
	var v any
	if err := yaml.Unmarshal([]byte(src), &v); err != nil {
		return "", i18n.E("err.convert.yaml", err)
	}
	v = stringifyKeys(v)
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", i18n.E("err.convert.json", err)
	}
	return string(out), nil
}

// stringifyKeys 把 YAML 可能产生的非字符串 key 转成字符串。
func stringifyKeys(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, vv := range x {
			x[k] = stringifyKeys(vv)
		}
		return x
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, vv := range x {
			m[fmt.Sprint(k)] = stringifyKeys(vv)
		}
		return m
	case []any:
		for i, vv := range x {
			x[i] = stringifyKeys(vv)
		}
		return x
	}
	return v
}

// JSONToCSV 把 JSON 对象数组转为 CSV（列按首次出现顺序）。
func JSONToCSV(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	rows, ok := v.([]any)
	if !ok {
		return "", i18n.E("err.convert.root_array")
	}
	var cols []string
	seen := map[string]bool{}
	objects := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m, ok := r.(map[string]any)
		if !ok {
			return "", i18n.E("err.convert.root_array")
		}
		objects = append(objects, m)
		for _, k := range orderedKeys(m) {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(cols)
	for _, m := range objects {
		rec := make([]string, len(cols))
		for i, c := range cols {
			rec[i] = cellString(m[c])
		}
		_ = w.Write(rec)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", i18n.E("err.convert.csv_parse", err)
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// orderedKeys 无法从 map 恢复原始插入顺序（JSON 解码到 map 丢顺序），
// 这里按字典序稳定输出列顺序。
func orderedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// 简单插入排序，避免引入 sort 包外的额外依赖
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

// CSVToJSON 把 CSV 转为 JSON 对象数组（保留表头顺序，值均为字符串）。
func CSVToJSON(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.convert.empty")
	}
	r := csv.NewReader(strings.NewReader(src))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err == io.EOF {
		return "", i18n.E("err.convert.csv_empty")
	}
	if err != nil {
		return "", i18n.E("err.convert.csv_parse", err)
	}
	if len(header) == 0 {
		return "", i18n.E("err.convert.csv_headers")
	}
	var buf bytes.Buffer
	buf.WriteString("[\n")
	first := true
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", i18n.E("err.convert.csv_parse", err)
		}
		if !first {
			buf.WriteString(",\n")
		}
		first = false
		buf.WriteString("  {\n")
		for i, h := range header {
			val := ""
			if i < len(rec) {
				val = rec[i]
			}
			kb, _ := json.Marshal(h)
			vb, _ := json.Marshal(val)
			buf.WriteString("    ")
			buf.Write(kb)
			buf.WriteString(": ")
			buf.Write(vb)
			if i < len(header)-1 {
				buf.WriteString(",")
			}
			buf.WriteString("\n")
		}
		buf.WriteString("  }")
	}
	buf.WriteString("\n]")
	return buf.String(), nil
}

// JSONToSQL 把 JSON 对象数组转成 INSERT INTO items (...) VALUES (...); 语句。
func JSONToSQL(src string) (string, error) {
	v, err := decodeJSON(src)
	if err != nil {
		return "", err
	}
	rows, ok := v.([]any)
	if !ok {
		return "", i18n.E("err.convert.root_array")
	}
	var objs []map[string]any
	seen := map[string]bool{}
	var cols []string
	for _, r := range rows {
		m, ok := r.(map[string]any)
		if !ok {
			return "", i18n.E("err.convert.root_array")
		}
		objs = append(objs, m)
		for _, k := range orderedKeys(m) {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	if len(cols) == 0 {
		return "", i18n.E("err.convert.root_array")
	}
	var b strings.Builder
	for _, m := range objs {
		b.WriteString("INSERT INTO items (")
		for i, c := range cols {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(quoteIdent(c))
		}
		b.WriteString(") VALUES (")
		for i, c := range cols {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(sqlValue(m[c]))
		}
		b.WriteString(");\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func quoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

func sqlValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case bool:
		if x {
			return "TRUE"
		}
		return "FALSE"
	case int64:
		return fmt.Sprint(x)
	case float64:
		return fmt.Sprint(x)
	case json.Number:
		return x.String()
	default:
		b, _ := json.Marshal(x)
		return "'" + strings.ReplaceAll(string(b), "'", "''") + "'"
	}
}
