package jsonx

import (
	"strings"
	"testing"
)

func TestEscapeNonASCII(t *testing.T) {
	src := `{"msg":"你好 world","emoji":"😀","nested":["中文"]}`
	out, err := Format(src, Options{Indent: "  ", EscapeNonASCII: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(out, '你') || strings.ContainsRune(out, '😀') {
		t.Fatalf("non-ASCII not escaped: %s", out)
	}
	if !strings.Contains(out, `\u4f60\u597d`) {
		t.Fatalf("missing unicode escape: %s", out)
	}
	// 表情符号需要代理对：😀 = U+1F600 → \ud83d\ude00
	if !strings.Contains(out, `\ud83d\ude00`) {
		t.Fatalf("missing surrogate pair: %s", out)
	}
	// 转义后仍是合法 JSON，且解析回来与原值一致
	back, err := Decode(out)
	if err != nil {
		t.Fatalf("escaped output invalid: %v", err)
	}
	m, _ := back.(map[string]any)
	if m["msg"] != "你好 world" || m["emoji"] != "😀" {
		t.Fatalf("roundtrip mismatch: %#v", m)
	}
	// 流式格式化也支持
	stream, err := FormatStream(src, Options{Indent: "  ", EscapeNonASCII: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(stream, '你') || !strings.Contains(stream, `\ud83d\ude00`) {
		t.Fatalf("stream escape failed: %s", stream)
	}
	// 压缩模式同样生效
	min, err := Format(src, Options{EscapeNonASCII: true})
	if err != nil || strings.ContainsRune(min, '你') {
		t.Fatalf("minify escape: %s %v", min, err)
	}
}

func TestStructDiff(t *testing.T) {
	a := `{"id":1,"user":{"name":"a","age":20},"tags":["x","y"],"keep":true}`
	b := `{"id":1,"user":{"name":"a","age":21,"city":"bj"},"tags":["x"],"keep":true,"extra":{"k":1}}`
	changes, err := StructDiff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range changes {
		got[c.Path] = c.Kind
	}
	want := map[string]string{
		"$.extra":     "added",
		"$.tags[1]":   "removed",
		"$.user.age":  "changed",
		"$.user.city": "added",
	}
	if len(got) != len(want) {
		t.Fatalf("changes=%v", changes)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("path %s = %q, want %q (all=%v)", k, got[k], v, changes)
		}
	}
	same, err := StructDiff(a, a)
	if err != nil || len(same) != 0 {
		t.Fatalf("same doc diff: %v %v", same, err)
	}
	// 非标识符 key 用 ["..."] 表示
	ch, err := StructDiff(`{"a b":1}`, `{"a b":2}`)
	if err != nil || len(ch) != 1 || ch[0].Path != `$["a b"]` {
		t.Fatalf("non-ident path: %v %v", ch, err)
	}
}

func TestValidateSchema(t *testing.T) {
	schema := `{
	  "type":"object",
	  "required":["id","name"],
	  "properties":{
	    "id":{"type":"integer","minimum":1,"maximum":100},
	    "name":{"type":"string","minLength":2,"maxLength":10,"pattern":"^[a-z]+$"},
	    "tags":{"type":"array","items":{"type":"string"},"uniqueItems":true,"maxItems":3},
	    "role":{"enum":["admin","user"]},
	    "email":{"$ref":"#/$defs/email"}
	  },
	  "additionalProperties":false,
	  "$defs":{"email":{"type":"string","pattern":"@"}}
	}`
	ok := `{"id":5,"name":"tol","tags":["a","b"],"role":"admin","email":"a@b"}`
	issues, err := ValidateSchema(ok, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("expected ok, got %v", issues)
	}
	bad := `{"id":0,"name":"T","tags":["a","a"],"role":"guest","email":"nope","extra":1}`
	issues, err = ValidateSchema(bad, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) < 6 {
		t.Fatalf("expected multiple issues, got %v", issues)
	}
	joined := ""
	for _, is := range issues {
		joined += is.Localize("en") + "\n"
	}
	for _, needle := range []string{"$.id: must be >= 1", "$.name: length must be >= 2", "$.name: does not match pattern", "$.tags: items must be unique", "$.role: value must be one of", "$.email: does not match pattern", "$: additional property not allowed: extra"} {
		if !strings.Contains(joined, needle) {
			t.Fatalf("missing %q in:\n%s", needle, joined)
		}
	}
	// 缺少必填字段
	issues, err = ValidateSchema(`{"id":1}`, schema)
	if err != nil || len(issues) != 1 || issues[0].Key != "schema.required" {
		t.Fatalf("required: %v %v", issues, err)
	}
	// 组合关键字
	combo := `{"oneOf":[{"type":"string"},{"type":"integer"}],"anyOf":[{"type":"number"}]}`
	if issues, err := ValidateSchema(`"x"`, combo); err != nil || len(issues) != 1 {
		t.Fatalf("combo string: %v %v", issues, err)
	}
	if issues, err := ValidateSchema(`true`, combo); err != nil || len(issues) < 2 {
		t.Fatalf("combo bool: %v %v", issues, err)
	}
	if _, err := ValidateSchema(`{}`, `[1]`); err == nil {
		t.Fatal("invalid schema root should error")
	}
}

func TestSchemaPrecisionDuplicatesAndBooleanSubschemas(t *testing.T) {
	// 大整数 const 不能因 float64 精度误判相等
	issues, err := ValidateSchema(`{"x":9007199254740992}`, `{"type":"object","properties":{"x":{"const":9007199254740993}}}`)
	if err != nil || len(issues) != 1 {
		t.Fatalf("big int const: issues=%v err=%v", issues, err)
	}
	// 1 与 1.0 语义相等
	issues, err = ValidateSchema(`{"x":1}`, `{"type":"object","properties":{"x":{"const":1.0}}}`)
	if err != nil || len(issues) != 0 {
		t.Fatalf("1 == 1.0 should pass: issues=%v err=%v", issues, err)
	}
	// 嵌套数值同样精确比较
	issues, err = ValidateSchema(`{"x":[9007199254740992]}`, `{"type":"object","properties":{"x":{"const":[9007199254740993]}}}`)
	if err != nil || len(issues) != 1 {
		t.Fatalf("nested big int const: issues=%v err=%v", issues, err)
	}
	// uniqueItems：前 200 字符相同但整体不同的长字符串不是重复
	prefix := strings.Repeat("x", 200)
	doc := `{"a":["` + prefix + `1","` + prefix + `2"]}`
	sch := `{"type":"object","properties":{"a":{"type":"array","uniqueItems":true}}}`
	issues, err = ValidateSchema(doc, sch)
	if err != nil || len(issues) != 0 {
		t.Fatalf("long distinct strings flagged duplicate: issues=%v err=%v", issues, err)
	}
	// 完全相同的长字符串仍应判重
	doc = `{"a":["` + prefix + `1","` + prefix + `1"]}`
	issues, err = ValidateSchema(doc, sch)
	if err != nil || len(issues) != 1 {
		t.Fatalf("identical long strings should be duplicate: issues=%v err=%v", issues, err)
	}
	// 布尔子 schema：properties:false、not:true、items:false、anyOf:[true]
	cases := []struct {
		doc, sch string
		want     int
	}{
		{`{"a":1}`, `{"type":"object","properties":{"a":false}}`, 1},
		{`{"a":1}`, `{"type":"object","properties":{"a":true}}`, 0},
		{`1`, `{"not":true}`, 1},
		{`1`, `{"not":false}`, 0},
		{`[1]`, `{"type":"array","items":false}`, 1},
		{`[1]`, `{"type":"array","items":true}`, 0},
		{`1`, `{"anyOf":[true,false]}`, 0},
		{`1`, `{"oneOf":[true,false]}`, 0},
	}
	for _, c := range cases {
		issues, err := ValidateSchema(c.doc, c.sch)
		if err != nil {
			t.Fatalf("%s / %s: %v", c.doc, c.sch, err)
		}
		if len(issues) != c.want {
			t.Errorf("%s / %s: issues=%v, want %d", c.doc, c.sch, issues, c.want)
		}
	}
}

func TestStructDiffNoTruncationFalseEqual(t *testing.T) {
	prefix := strings.Repeat("a", 200)
	changes, err := StructDiff(`{"s":"`+prefix+`1","n":9007199254740992}`, `{"s":"`+prefix+`2","n":9007199254740993}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %+v", changes)
	}
}
