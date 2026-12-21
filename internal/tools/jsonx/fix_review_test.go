package jsonx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// --- Schema: $ref 环 / 总步骤预算 / 精确数值约束 ---

func TestSchemaRefCyclesReturnLocalizedErrorFast(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		doc    string
	}{
		{"self", `{"$ref":"#"}`, `{}`},
		{"self_root_pointer", `{"$ref":"#/"}`, `1`},
		{"self_allof", `{"allOf":[{"$ref":"#"}]}`, `{}`},
		{"self_oneof", `{"oneOf":[{"type":"string"},{"$ref":"#"}]}`, `1`},
		{"self_anyof_nested", `{"type":"object","properties":{"next":{"$ref":"#"}},"oneOf":[{"type":"object"},{"$ref":"#"}]}`, `{"next":{"next":{}}}`},
		{"branching_self", `{"oneOf":[{"$ref":"#"},{"$ref":"#"}],"allOf":[{"$ref":"#"},{"$ref":"#"}]}`, `1`},
		{"mutual", `{"$defs":{"a":{"$ref":"#/$defs/b"},"b":{"$ref":"#/$defs/a"}},"$ref":"#/$defs/a"}`, `{}`},
		{"mutual_through_combinators", `{"$defs":{"a":{"allOf":[{"$ref":"#/$defs/b"}]},"b":{"oneOf":[{"type":"number"},{"$ref":"#/$defs/a"}]}},"$ref":"#/$defs/a"}`, `1`},
		{"cycle_in_defs_property", `{"$defs":{"node":{"type":"object","properties":{"child":{"$ref":"#/$defs/node"}}}},"$ref":"#/$defs/node"}`, `{"child":{"child":{}}}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			issues, err := ValidateSchema(c.doc, c.schema)
			elapsed := time.Since(start)
			if err == nil {
				t.Fatalf("cyclic schema should return error, got issues=%v", issues)
			}
			if issues != nil {
				t.Fatalf("on fatal schema error issues should be nil, got %v", issues)
			}
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != "err.schema.ref_cycle" {
				t.Fatalf("want localized err.schema.ref_cycle, got %T %v", err, err)
			}
			if elapsed > time.Second {
				t.Fatalf("cycle detection took too long: %v", elapsed)
			}
			zh := err.Error()
			if strings.ContainsAny(zh, "%!") || !strings.Contains(zh, "循环") {
				t.Fatalf("zh error not localized properly: %q", zh)
			}
			en := i18n.FormatError(i18n.En, err)
			if !strings.Contains(en, "cycle") || !strings.Contains(en, "$ref") {
				t.Fatalf("en error not localized properly: %q", en)
			}
		})
	}
}

func TestSchemaStepBudgetStopsExponentialBranches(t *testing.T) {
	// 共享 $ref 的 DAG（无环）也能让 allOf 分支指数增长：每个 aN 引用两次 a(N-1)。
	var b strings.Builder
	b.WriteString(`{"$defs":{"a0":{"anyOf":[{"type":"string"},{"type":"number"}]}`)
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&b, `,"a%d":{"allOf":[{"$ref":"#/$defs/a%d"},{"$ref":"#/$defs/a%d"}]}`, i, i-1, i-1)
	}
	b.WriteString(`},"$ref":"#/$defs/a24"}`)
	schema := b.String()
	start := time.Now()
	issues, err := ValidateSchema(`1`, schema)
	elapsed := time.Since(start)
	if err == nil || issues != nil {
		t.Fatalf("exponential schema should hit step budget: issues=%v err=%v", issues, err)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.schema.too_complex" {
		t.Fatalf("want err.schema.too_complex, got %T %v", err, err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("step budget took too long: %v", elapsed)
	}
	if zh := err.Error(); strings.Contains(zh, "%!") || !strings.Contains(zh, "步") {
		t.Fatalf("zh step-budget error malformed: %q", zh)
	}
	if en := i18n.FormatError(i18n.En, err); !strings.Contains(en, "step limit") {
		t.Fatalf("en step-budget error malformed: %q", en)
	}
}

func TestSchemaExactNumericConstraints(t *testing.T) {
	one := func(t *testing.T, doc, sch string) SchemaIssue {
		t.Helper()
		issues, err := ValidateSchema(doc, sch)
		if err != nil {
			t.Fatal(err)
		}
		if len(issues) != 1 {
			t.Fatalf("doc=%s schema=%s: want 1 issue, got %v", doc, sch, issues)
		}
		return issues[0]
	}
	// minimum：9007199254740992 小于 9007199254740993，float64 会误判为相等。
	is := one(t, `{"x":9007199254740992}`, `{"properties":{"x":{"minimum":9007199254740993}}}`)
	if is.Key != "schema.minimum" || is.Args[0] != "9007199254740993" {
		t.Fatalf("minimum issue must preserve exact schema text: %+v", is)
	}
	if en := is.Localize(i18n.En); !strings.Contains(en, "must be >= 9007199254740993") {
		t.Fatalf("minimum localized text: %q", en)
	}
	// 正好等于边界应通过（精确比较，不因 float64 舍入失败）。
	if issues, err := ValidateSchema(`{"x":9007199254740993}`, `{"properties":{"x":{"minimum":9007199254740993,"maximum":9007199254740993}}}`); err != nil || len(issues) != 0 {
		t.Fatalf("exact boundary should pass: issues=%v err=%v", issues, err)
	}
	// maximum：9007199254740993 > 9007199254740992。
	is = one(t, `{"x":9007199254740993}`, `{"properties":{"x":{"maximum":9007199254740992}}}`)
	if is.Key != "schema.maximum" || is.Args[0] != "9007199254740992" {
		t.Fatalf("maximum issue: %+v", is)
	}
	// exclusiveMinimum / exclusiveMaximum 同样精确。
	is = one(t, `{"x":9007199254740993}`, `{"properties":{"x":{"exclusiveMinimum":9007199254740993}}}`)
	if is.Key != "schema.exclusive_minimum" || is.Args[0] != "9007199254740993" {
		t.Fatalf("exclusiveMinimum issue: %+v", is)
	}
	is = one(t, `{"x":9007199254740992}`, `{"properties":{"x":{"exclusiveMaximum":9007199254740992}}}`)
	if is.Key != "schema.exclusive_maximum" || is.Args[0] != "9007199254740992" {
		t.Fatalf("exclusiveMaximum issue: %+v", is)
	}
	// multipleOf：float64 下 9007199254740993/3 会被误判为非整数，9007199254740995/2 会被误判为整数。
	if issues, err := ValidateSchema(`{"x":9007199254740993}`, `{"properties":{"x":{"multipleOf":3}}}`); err != nil || len(issues) != 0 {
		t.Fatalf("9007199254740993 is an exact multiple of 3: issues=%v err=%v", issues, err)
	}
	is = one(t, `{"x":9007199254740995}`, `{"properties":{"x":{"multipleOf":2}}}`)
	if is.Key != "schema.multiple_of" || is.Args[0] != "2" {
		t.Fatalf("multipleOf issue: %+v", is)
	}
	if issues, err := ValidateSchema(`{"x":0.3}`, `{"properties":{"x":{"multipleOf":0.1}}}`); err != nil || len(issues) != 0 {
		t.Fatalf("0.3 is a multiple of 0.1: issues=%v err=%v", issues, err)
	}
	is = one(t, `{"x":0.35}`, `{"properties":{"x":{"multipleOf":0.1}}}`)
	if is.Key != "schema.multiple_of" || is.Args[0] != "0.1" {
		t.Fatalf("multipleOf decimal: %+v", is)
	}
	// 错误信息保留 schema 里的原始十进制写法（1.50 不格式化成 1.5）。
	is = one(t, `{"x":1.4}`, `{"properties":{"x":{"minimum":1.50}}}`)
	if en := is.Localize(i18n.En); !strings.Contains(en, "must be >= 1.50") {
		t.Fatalf("decimal text lost: %q", en)
	}
	// type: integer 用精确分母判断，9007199254740993.5 不能被 float64 舍入成整数。
	is = one(t, `{"x":9007199254740993.5}`, `{"properties":{"x":{"type":"integer"}}}`)
	if is.Key != "schema.type" || !strings.Contains(is.Localize(i18n.En), "got number") {
		t.Fatalf("big fractional value misclassified: %+v / %s", is, is.Localize(i18n.En))
	}
	// 长度 / 个数约束也保留原始文本。
	is = one(t, `{"s":"a"}`, `{"properties":{"s":{"minLength":2.0}}}`)
	if is.Key != "schema.min_length" || is.Args[0] != "2.0" {
		t.Fatalf("minLength text: %+v", is)
	}
}

func TestSchemaAdditionalItemsUsesDedicatedKey(t *testing.T) {
	schema := `{"type":"array","items":[{"type":"integer"},{"type":"string"}],"additionalItems":false}`
	issues, err := ValidateSchema(`[1,"a",2]`, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 {
		t.Fatalf("want 1 issue, got %v", issues)
	}
	is := issues[0]
	if is.Key != "schema.additional_items" || is.Path != "$[2]" {
		t.Fatalf("issue=%+v", is)
	}
	if en := is.Localize(i18n.En); en != "$[2]: additional array item not allowed: 2" {
		t.Fatalf("en=%q", en)
	}
	if zh := is.Localize(i18n.ZhHans); strings.Contains(zh, "%!") || !strings.Contains(zh, "额外数组元素") {
		t.Fatalf("zh=%q", zh)
	}
}

// --- jq: 超时 / 结果条数 / 字节预算 ---

func TestJQInfiniteExpressionsTimeOutFast(t *testing.T) {
	for _, expr := range []string{`range(0; infinite)`, `repeat(1)`, `while(true; .)`} {
		t.Run(expr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
			defer cancel()
			start := time.Now()
			// 条数 / 字节预算放宽，专门验证超时路径（独立于结果预算）。
			out, err := queryWithLimits(ctx, `null`, expr, 1<<30, 1<<30)
			elapsed := time.Since(start)
			if err == nil {
				t.Fatalf("infinite jq expression should time out, got output len=%d", len(out))
			}
			if out != "" {
				t.Fatalf("timed out query should return empty output, got %q", out)
			}
			if elapsed > 2*time.Second {
				t.Fatalf("timeout not enforced promptly: %v", elapsed)
			}
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != "err.jsonx.jq_timeout" {
				t.Fatalf("want err.jsonx.jq_timeout, got %T %v", err, err)
			}
			if zh := err.Error(); strings.Contains(zh, "%!") || !strings.Contains(zh, "超时") {
				t.Fatalf("zh timeout text malformed: %q", zh)
			}
			if en := i18n.FormatError(i18n.En, err); !strings.Contains(en, "timed out") {
				t.Fatalf("en timeout text malformed: %q", en)
			}
		})
	}
	// 已经取消的 ctx 立即失败。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := QueryWithContext(ctx, `null`, `range(0; infinite)`); err == nil {
		t.Fatal("canceled context should fail")
	}
	// 经公开 API 的无限表达式：即使每个结果较慢，也必须在预算内中止。
	ctx2, cancel2 := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel2()
	if _, err := QueryWithContext(ctx2, `null`, `range(0; infinite) | [range(0; 50000)]`); err == nil {
		t.Fatal("public API infinite expression should time out")
	}
}

func TestJQResultItemsAndBytesBudget(t *testing.T) {
	// 条数上限：10001 条即报错。
	start := time.Now()
	_, err := Query(`null`, `range(0; 20000)`)
	if err == nil {
		t.Fatal("too many jq results should error")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.jsonx.jq_items" {
		t.Fatalf("want err.jsonx.jq_items, got %T %v", err, err)
	}
	if zh := err.Error(); strings.Contains(zh, "%!") || !strings.Contains(zh, "10000") {
		t.Fatalf("zh items error: %q", zh)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("items budget check too slow: %v", time.Since(start))
	}

	// 字节上限：约 300 KiB 的字符串重复输出 20 次，超过 4 MiB 输出预算。
	big := strconv.Quote(strings.Repeat("x", 300<<10))
	start = time.Now()
	_, err = Query(big, `. as $x | range(0; 20) | $x`)
	if err == nil {
		t.Fatal("oversized jq output should error")
	}
	if !errors.As(err, &ie) || ie.Key != "err.jsonx.jq_bytes" {
		t.Fatalf("want err.jsonx.jq_bytes, got %T %v", err, err)
	}
	if zh := err.Error(); strings.Contains(zh, "%!") || !strings.Contains(zh, "MB") {
		t.Fatalf("zh bytes error: %q", zh)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("bytes budget check too slow: %v", time.Since(start))
	}

	// 正常查询仍按原格式输出。
	out, err := Query(`{"a":[1,2],"b":"x"}`, `.a[]`)
	if err != nil || out != "1\n2" {
		t.Fatalf("normal jq output changed: %q %v", out, err)
	}
}

// --- JSONC 错误定位与截断 JSON 的 SyntaxError ---

func TestJSONCInvalidLocationMapsToOriginalSource(t *testing.T) {
	// 行注释后真正的错误在第 4 行：旧实现用未清理原文校验会把错误指向第 2 行的注释。
	src := "{\n  // comment\n  \"a\": 1,\n  \"b\": }\n"
	err := Validate(src)
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("want *SyntaxError, got %T %v", err, err)
	}
	if se.Line != 4 || se.Col != 8 {
		t.Fatalf("JSONC comment case: want line 4 col 8, got line %d col %d (%s)", se.Line, se.Col, err.Error())
	}
	if en := se.Localize(i18n.En); !strings.Contains(en, "line 4, column 8") {
		t.Fatalf("en position: %q", en)
	}
	if _, err := Format(src, Options{Indent: "  "}); err == nil {
		t.Fatal("Format should fail on invalid JSONC")
	} else if !errors.As(err, &se) || se.Line != 4 || se.Col != 8 {
		t.Fatalf("Format JSONC position=%+v err=%v", se, err)
	}
	if _, err := Decode(src); err == nil {
		t.Fatal("Decode should fail on invalid JSONC")
	} else if !errors.As(err, &se) || se.Line != 4 || se.Col != 8 {
		t.Fatalf("Decode JSONC position=%+v err=%v", se, err)
	}

	// 行内块注释让后续列在清理后左移：位置应映射回原文（} 位于第 15 列）。
	inline := `{"a": /* c */ }`
	err = Validate(inline)
	if !errors.As(err, &se) {
		t.Fatalf("want *SyntaxError, got %T %v", err, err)
	}
	if se.Line != 1 || se.Col != 15 {
		t.Fatalf("inline block comment: want line 1 col 15, got line %d col %d (%s)", se.Line, se.Col, err.Error())
	}
	if en := se.Localize(i18n.En); !strings.Contains(en, "line 1, column 15") {
		t.Fatalf("inline en position: %q", en)
	}

	// 合法 JSONC 仍能正常格式化。
	valid := "{\n  // c\n  \"a\": [1, 2,],\n}"
	if out, err := Format(valid, Options{Indent: "  "}); err != nil || !strings.Contains(out, `"a": [`) {
		t.Fatalf("valid JSONC should format: %q %v", out, err)
	}
}

func TestTruncatedJSONReturnsLocalizedSyntaxError(t *testing.T) {
	inputs := []string{`{"a":`, `{"a":1`, `[1,2,`, `"abc`, `tru`}
	checks := []struct {
		name string
		run  func(src string) error
	}{
		{"Validate", func(src string) error { return Validate(src) }},
		{"Format", func(src string) error { _, err := Format(src, Options{Indent: "  "}); return err }},
		{"ValidateStream", func(src string) error { return ValidateStream(src) }},
		{"FormatStream", func(src string) error { _, err := FormatStream(src, Options{Indent: "  "}); return err }},
	}
	for _, src := range inputs {
		wantLine, wantCol := Position(src, int64(len(src)))
		for _, c := range checks {
			t.Run(c.name+"/"+strconv.Quote(src), func(t *testing.T) {
				err := c.run(src)
				if err == nil {
					t.Fatal("truncated JSON should error")
				}
				// 面向 UI：必须能被 errors.As 取到 *SyntaxError，带末尾行列与本地化 key。
				var se *SyntaxError
				if !errors.As(err, &se) {
					t.Fatalf("want *SyntaxError for UI localization, got %T %v", err, err)
				}
				if se.Key != "err.json.unexpected_eof" {
					t.Fatalf("key=%q, want err.json.unexpected_eof (detail=%q)", se.Key, se.Detail)
				}
				if se.Line != wantLine || se.Col != wantCol {
					t.Fatalf("want Position(src,len)=(%d,%d), got (%d,%d)", wantLine, wantCol, se.Line, se.Col)
				}
				zh := err.Error()
				if strings.Contains(zh, "unexpected EOF") || strings.Contains(zh, "%!") {
					t.Fatalf("bare/unlocalized error leaked: %q", zh)
				}
				if !strings.Contains(zh, "意外结束") || !strings.Contains(zh, "第") {
					t.Fatalf("zh error lacks localized message/position: %q", zh)
				}
				en := i18n.FormatError(i18n.En, err)
				if !strings.Contains(en, "Unexpected end of JSON input") || !strings.Contains(en, "line ") {
					t.Fatalf("en error not localized: %q", en)
				}
			})
		}
	}
	// 多行截断：位置应指向输入末尾。
	multi := "{\n  \"a\": 1,\n  \"b\":\n"
	wantLine, wantCol := Position(multi, int64(len(multi)))
	for _, err := range []error{Validate(multi), ValidateStream(multi)} {
		var se *SyntaxError
		if !errors.As(err, &se) || se.Line != wantLine || se.Col != wantCol || se.Key != "err.json.unexpected_eof" {
			t.Fatalf("multiline truncated error: %#v (want line %d col %d)", err, wantLine, wantCol)
		}
	}
}

// --- ToGoStruct: 特殊键名的安全 tag / 逗号语义 / 可被 go/parser 解析 ---

func jsonObjWithKey(t *testing.T, key string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{key: 1})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func parseGeneratedGo(t *testing.T, out string) *ast.File {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "gen.go", "package p\n\n"+out, parser.AllErrors)
	if err != nil {
		t.Fatalf("generated Go does not parse: %v\n%s", err, out)
	}
	return f
}

func structField(t *testing.T, f *ast.File, typeName, out string) *ast.StructType {
	t.Helper()
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != typeName {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				t.Fatalf("%s is not a struct", typeName)
			}
			return st
		}
	}
	t.Fatalf("struct %s not found in generated output:\n%s", typeName, out)
	return nil
}

func TestToGoStructSpecialKeysParseAndKeepTags(t *testing.T) {
	keys := []string{"a`b", `a"b`, "a,b", "a\nb", `a\b`}
	for _, key := range keys {
		t.Run(strconv.Quote(key), func(t *testing.T) {
			out, err := ToGoStruct(jsonObjWithKey(t, key), "Root")
			if err != nil {
				t.Fatal(err)
			}
			f := parseGeneratedGo(t, out)
			st := structField(t, f, "Root", out)
			if len(st.Fields.List) != 1 {
				t.Fatalf("want 1 field, got %d:\n%s", len(st.Fields.List), out)
			}
			field := st.Fields.List[0]
			if strings.Contains(key, ",") {
				// 逗号是 json tag 的选项分隔符：不能输出 json:"a,b" 这种会被
				// encoding/json 误读为 name=a + option=b 的 tag；改由生成方法显式映射。
				if field.Tag != nil {
					t.Fatalf("comma key must not get a misleading json tag: %s\n%s", field.Tag.Value, out)
				}
				if strings.Contains(out, `json:"a,b"`) {
					t.Fatalf("raw comma tag leaked:\n%s", out)
				}
				if !strings.Contains(out, "cannot be represented in a json tag") {
					t.Fatalf("missing explicit comma comment:\n%s", out)
				}
			} else {
				if field.Tag == nil {
					t.Fatalf("missing tag for %q:\n%s", key, out)
				}
				tagLit, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					t.Fatalf("tag literal is not a valid Go string literal %q: %v", field.Tag.Value, err)
				}
				if got := reflect.StructTag(tagLit).Get("json"); got != key {
					t.Fatalf("tag json name=%q, want %q (tag literal %q)\n%s", got, key, field.Tag.Value, out)
				}
				if strings.ContainsRune(key, '`') && !strings.HasPrefix(field.Tag.Value, `"`) {
					t.Fatalf("backtick key must use a double-quoted escaped tag literal, got %s", field.Tag.Value)
				}
			}
			// 这些键都不能被 encoding/json 的 struct tag 原样表示（引号/反斜杠/
			// 换行/反引号/逗号），必须生成显式 JSON 方法，保证运行时映射正确。
			if !strings.Contains(out, "UnmarshalJSON") || !strings.Contains(out, "MarshalJSON") {
				t.Fatalf("missing generated JSON methods:\n%s", out)
			}
			if strings.Contains(key, ",") && strings.Count(out, strconv.Quote(key)) < 2 {
				t.Fatalf("comma key must appear as Go string literal in methods:\n%s", out)
			}
			if !strings.Contains(out, `import "encoding/json"`) {
				t.Fatalf("missing encoding/json import:\n%s", out)
			}
		})
	}
}

func TestToGoStructAllSpecialKeysTogether(t *testing.T) {
	src := `{"a` + "`" + `b":1,"a\"b":2,"a,b":3,"a\nb":4,"a\\b":5,"normal":6}`
	out, err := ToGoStruct(src, "Root")
	if err != nil {
		t.Fatal(err)
	}
	f := parseGeneratedGo(t, out)
	st := structField(t, f, "Root", out)
	if len(st.Fields.List) != 6 {
		t.Fatalf("want 6 fields, got %d:\n%s", len(st.Fields.List), out)
	}
	// 每个键都必须出现在生成的 UnmarshalJSON 的显式映射中（以 Go 字符串字面量形式）。
	for _, key := range []string{"a`b", `a"b`, "a,b", "a\nb", `a\b`, "normal"} {
		if !strings.Contains(out, strconv.Quote(key)+"]") && !strings.Contains(out, strconv.Quote(key)+":") {
			t.Errorf("key %q missing from generated JSON methods:\n%s", key, out)
		}
	}
	// 普通键仍保留传统反引号 tag；特殊键不破坏源码。
	if !strings.Contains(out, "Normal int64 `json:\"normal\"`") {
		t.Fatalf("normal key tag changed:\n%s", out)
	}
	// 嵌套对象里出现特殊键时，外层与内层类型都要能解析且内层有显式方法。
	nested := `{"outer":{"a,b":1,"ok":2}}`
	out2, err := ToGoStruct(nested, "Root")
	if err != nil {
		t.Fatal(err)
	}
	parseGeneratedGo(t, out2)
	if strings.Count(out2, "UnmarshalJSON") != 1 {
		t.Fatalf("expected only the inner struct to need custom methods:\n%s", out2)
	}
	if !strings.Contains(out2, `"a,b":`) {
		t.Fatalf("nested special key missing:\n%s", out2)
	}
}

// 确保错误/文案辅助函数对截断细节不泄露英文原始错误。
func TestSyntaxErrorUIFacingFields(t *testing.T) {
	src := `{"a":`
	line, col := Position(src, int64(len(src)))
	se := &SyntaxError{Line: line, Col: col, Key: "err.json.unexpected_eof"}
	if se.Error() != i18n.T(i18n.ZhHans, "err.json.position", line, col, i18n.T(i18n.ZhHans, "err.json.unexpected_eof")) {
		t.Fatalf("Error() should render zh-Hans with position: %q", se.Error())
	}
	if se.Localize(i18n.En) != i18n.T(i18n.En, "err.json.position", line, col, i18n.T(i18n.En, "err.json.unexpected_eof")) {
		t.Fatalf("Localize(en) mismatch: %q", se.Localize(i18n.En))
	}
	gotLine, gotCol := Position(src, int64(len(src)))
	if gotLine != line || gotCol != col {
		t.Fatal("Position sanity")
	}
}
