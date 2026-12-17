package jsonx

import (
	"strings"
	"testing"
)

func TestFormatPrettyAndMinify(t *testing.T) {
	src := `{"b":1,"a":[1,2,{"c":true}]}`
	out, err := Format(src, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"b\": 1,\n  \"a\": [\n    1,\n    2,\n    {\n      \"c\": true\n    }\n  ]\n}"
	if out != want {
		t.Fatalf("pretty:\n%s\nwant:\n%s", out, want)
	}
	// 顺序保持
	if strings.Index(out, `"b"`) > strings.Index(out, `"a"`) {
		t.Fatal("格式化不应改变键顺序")
	}
	min, err := Minify(src)
	if err != nil {
		t.Fatal(err)
	}
	if min != `{"b":1,"a":[1,2,{"c":true}]}` {
		t.Fatalf("minify: %s", min)
	}
}

func TestFormatSortKeys(t *testing.T) {
	out, err := Format(`{"b":1,"a":2,"c":{"z":1,"y":2}}`, Options{Indent: "  ", SortKeys: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(out, `"a"`) > strings.Index(out, `"b"`) {
		t.Fatalf("应按键排序：%s", out)
	}
	if strings.Index(out, `"y"`) > strings.Index(out, `"z"`) {
		t.Fatalf("嵌套也应排序：%s", out)
	}
}

func TestFormatKeepsBigNumbers(t *testing.T) {
	src := `{"n":12345678901234567890,"f":1.50}`
	out, err := Format(src, Options{Indent: "  ", SortKeys: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "12345678901234567890") {
		t.Fatalf("大整数精度丢失：%s", out)
	}
	// 不排序时走 json.Indent，保留原文
	out2, err := Format(src, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out2, "1.50") {
		t.Fatalf("原始数字文本被改写：%s", out2)
	}
}

func TestSyntaxErrorPosition(t *testing.T) {
	src := "{\n  \"a\": 1,\n  \"b\": }\n"
	err := Validate(src)
	se, ok := err.(*SyntaxError)
	if !ok {
		t.Fatalf("want *SyntaxError, got %T %v", err, err)
	}
	if se.Line != 3 {
		t.Fatalf("行号应为 3，实际 %d（%v）", se.Line, err)
	}
	if !strings.Contains(err.Error(), "第 3 行第") {
		t.Fatalf("error text: %s", err.Error())
	}
}

func TestEmptyAndTrailingContent(t *testing.T) {
	if err := Validate("  "); err == nil {
		t.Fatal("空输入应报错")
	}
	err := Validate(`{"a":1} extra`)
	if err == nil {
		t.Fatal("多余内容应报错")
	}
}

func TestJSONC(t *testing.T) {
	src := `{
  // 注释
  "a": 1, /* 块注释 */
  "b": [1, 2,],
}`
	out, err := Format(src, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "注释") || strings.Contains(out, "2,") {
		t.Fatalf("JSONC 清理不干净：%s", out)
	}
	if !strings.Contains(out, `"a": 1`) {
		t.Fatalf("JSONC 结果异常：%s", out)
	}
	// 字符串里的 // 不能被当成注释
	src2 := `{"url":"https://example.org/a//b","c":",}"}`
	out2, err := Format(src2, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out2, "https://example.org/a//b") || !strings.Contains(out2, ",}") {
		t.Fatalf("字符串内容被破坏：%s", out2)
	}
}

func TestQuery(t *testing.T) {
	src := `{"items":[{"n":1},{"n":2},{"n":3}],"name":"tol"}`
	out, err := Query(src, `.name`)
	if err != nil {
		t.Fatal(err)
	}
	if out != `"tol"` {
		t.Fatalf("got %q", out)
	}
	out, err = Query(src, `.items[] | select(.n > 1) | .n`)
	if err != nil {
		t.Fatal(err)
	}
	if out != "2\n3" {
		t.Fatalf("got %q", out)
	}
	if _, err := Query(src, `.items[`); err == nil {
		t.Fatal("语法错误应报错")
	}
	if _, err := Query("{bad", `.a`); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
}

func TestToGoStruct(t *testing.T) {
	src := `{"id":1,"name":"a","tags":["x"],"addr":{"city":"c","zip":"z"},"ext":null}`
	out, err := ToGoStruct(src, "User")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"type User struct {",
		"Id int64 `json:\"id\"`",
		"Tags []string `json:\"tags\"`",
		"Addr Addr `json:\"addr\"`",
		"type Addr struct {",
		"City string `json:\"city\"`",
		"Ext any `json:\"ext\"`",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %q\n%s", want, out)
		}
	}
}

func TestToTSInterface(t *testing.T) {
	src := `{"id":1,"ok":true,"items":[{"k":"v"}],"user-name":"x"}`
	out, err := ToTSInterface(src, "Resp")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"export interface Resp {",
		"id: number;",
		"ok: boolean;",
		"items: ItemsItem[];",
		`"user-name": string;`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %q\n%s", want, out)
		}
	}
}
