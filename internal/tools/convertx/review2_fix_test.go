package convertx

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// --- QueryToJSON: 数组下标上限与混合形态冲突 ---

func TestQueryToJSONHugeIndexRejectedFast(t *testing.T) {
	for _, q := range []string{"a[1000000000]=x", "a[100001]=x", "a[0][100001]=x", "a[100001][b]=x"} {
		start := time.Now()
		out, err := QueryToJSON(q)
		elapsed := time.Since(start)
		if err == nil {
			t.Fatalf("QueryToJSON(%q) should reject index above limit, got %d bytes", q, len(out))
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.convert.query_index" {
			t.Fatalf("QueryToJSON(%q): want localized err.convert.query_index, got %T %v", q, err, err)
		}
		if elapsed > 200*time.Millisecond {
			t.Fatalf("QueryToJSON(%q) too slow to reject: %v", q, elapsed)
		}
		zh := err.Error()
		en := i18n.FormatError(i18n.En, err)
		if strings.Contains(zh, "%!") || !strings.Contains(zh, "100000") {
			t.Fatalf("zh index error malformed: %q", zh)
		}
		if strings.Contains(en, "%!") || !strings.Contains(en, "exceeds the limit") {
			t.Fatalf("en index error malformed: %q", en)
		}
	}
	// 上限内最大下标仍可解析（100001 个槽位，含 100000 个 null）；不能因上限误伤。
	start := time.Now()
	out, err := QueryToJSON("a[100000]=x")
	if err != nil {
		t.Fatalf("a[100000] should be allowed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("a[100000] parse too slow: %v", elapsed)
	}
	var parsed any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("a[100000] output invalid JSON: %v", err)
	}
	arr, ok := parsed.(map[string]any)["a"].([]any)
	if !ok || len(arr) != 100001 || arr[100000] != "x" {
		t.Fatalf("a[100000] shape wrong: len=%d", len(arr))
	}
}

func TestQueryToJSONMixedShapesReturnConflict(t *testing.T) {
	mixed := []string{
		"a[0]=x&a[b]=y",       // 数组下标 + 对象键
		"a[b]=y&a[0]=x",       // 反序
		"a=1&a[b]=2",          // 标量 + 对象键
		"a[b]=1&a=2",          // 反序
		"a=1&a[0]=2",          // 标量 + 数组下标
		"a[0]=2&a=1",          // 反序
		"a[0]=x&a[]=y",        // 数组 + 空方括号追加形态
		"a[]=y&a[0]=x",        // 反序
		"a[b]=1&a[b][0]=2",    // 对象键值先为标量，后作为父节点接数组
		"a[0]=x&a[0][b]=y",    // 数组槽位先为标量，后作为父节点接对象
		"a[b]=1&a[b][c]=2",    // 标量 + 更深对象键
		"a[0][b]=x&a[0][b]=y", // 同一路径重复标量本身允许；混用形态由下一行覆盖
	}
	// 最后一项 `a[0][b]` 重复标量是同一形态（list），单独验证不报错、不丢值。
	for _, q := range mixed[:len(mixed)-1] {
		out, err := QueryToJSON(q)
		if err == nil {
			t.Fatalf("QueryToJSON(%q) should return mixed-shape conflict, got %s", q, out)
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.convert.query_mixed" {
			t.Fatalf("QueryToJSON(%q): want err.convert.query_mixed, got %T %v", q, err, err)
		}
		zh := err.Error()
		en := i18n.FormatError(i18n.En, err)
		for _, text := range []string{zh, en} {
			if strings.Contains(text, "%!") || strings.Contains(text, "%v") {
				t.Fatalf("QueryToJSON(%q) placeholder misuse: %q", q, text)
			}
		}
		if !strings.Contains(zh, "a") || !strings.Contains(zh, "混用") {
			t.Fatalf("QueryToJSON(%q) zh error lacks path/reason: %q", q, zh)
		}
		if !strings.Contains(en, "cannot mix") {
			t.Fatalf("QueryToJSON(%q) en error malformed: %q", q, en)
		}
	}
	// 同一形态的重复标量不丢值：a[0][b] 重复两次 → ["x","y"]。
	j, err := QueryToJSON("a[0][b]=x&a[0][b]=y")
	if err != nil {
		t.Fatalf("repeated scalar at same path should be allowed: %v", err)
	}
	if want := decodeConvAny(t, `{"a":[{"b":["x","y"]}]}`); !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("repeated scalar output: %s", j)
	}

	// 普通单一形态保持：数组 / 嵌套数组 / 对象 / 重复键数组 / 顶层数字键。
	valid := []struct{ q, want string }{
		{"a[0]=x&a[1]=y", `{"a":["x","y"]}`},
		{"a[0][b]=x&a[0][c]=y", `{"a":[{"b":"x","c":"y"}]}`},
		{"a[b]=1&a[c]=2", `{"a":{"b":"1","c":"2"}}`},
		{"a=1&a=2", `{"a":["1","2"]}`},
		{"0=x&1=y", `{"0":"x","1":"y"}`},
	}
	for _, c := range valid {
		got, err := QueryToJSON(c.q)
		if err != nil {
			t.Errorf("QueryToJSON(%q) unexpected error: %v", c.q, err)
			continue
		}
		if !reflect.DeepEqual(decodeConvAny(t, got), decodeConvAny(t, c.want)) {
			t.Errorf("QueryToJSON(%q) = %s, want %s", c.q, got, c.want)
		}
	}
}

// --- XML: 空数组哨兵 + sanitize 重名唯一后缀 ---

func TestXMLEmptyArraySentinelRoundTrip(t *testing.T) {
	cases := []struct{ src, wantJSON string }{
		{`{"items":[]}`, `{"root":{"items":[]}}`},
		{`[]`, `{"root":[]}`},
		{`{"a":{"b":[]}}`, `{"a":{"b":[]}}`},
		{`[[],[]]`, `{"root":{"item":[[],[]]}}`},
		{`{"items":[],"n":1}`, `{"root":{"items":[],"n":1}}`},
	}
	for _, c := range cases {
		x, err := JSONToXML(c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		assertSingleRootXML(t, x)
		j, err := XMLToJSON(x)
		if err != nil {
			t.Fatalf("%s → XMLToJSON: %v\n%s", c.src, err, x)
		}
		if got, want := decodeConvAny(t, j), decodeConvAny(t, c.wantJSON); !reflect.DeepEqual(got, want) {
			t.Fatalf("empty array roundtrip %s:\nxml=%s\n got=%s\nwant=%s", c.src, x, j, c.wantJSON)
		}
	}
	// 哨兵属性不能被普通文本 / 属性值误触发：普通同名属性带文本时应保持常规解析。
	j, err := XMLToJSON(`<root tol-empty-array="true">text</root>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(j, "[]") {
		t.Fatalf("sentinel with text should not become empty array: %s", j)
	}
}

func TestXMLSanitizedDuplicateKeysDoNotMerge(t *testing.T) {
	src := `{"":1,"😀":2," ":3,":":4,"a b":5,"a:b":6,"a_b":7,"_2":8}`
	x, err := JSONToXML(src)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	j, err := XMLToJSON(x)
	if err != nil {
		t.Fatalf("sanitized duplicate XML should parse: %v\n%s", err, x)
	}
	got := decodeConvAny(t, j)
	root, ok := got.(map[string]any)["root"].(map[string]any)
	if !ok {
		t.Fatalf("root not object: %s", j)
	}
	if len(root) != 8 {
		t.Fatalf("8 distinct keys should stay 8 distinct elements, got %d keys: %v\n%s", len(root), root, x)
	}
	values := map[string]bool{}
	for _, v := range root {
		if _, isArr := v.([]any); isArr {
			t.Fatalf("sanitized duplicate keys were merged into an array: %v\n%s", root, x)
		}
		values[fmt.Sprint(v)] = true
	}
	for i := 1; i <= 8; i++ {
		if !values[fmt.Sprint(i)] {
			t.Fatalf("value %d lost in sanitized duplicates: %v\n%s", i, root, x)
		}
	}
	rootXML := x
	// 嵌套对象里的重名 sibling 也应保留：顺序稳定后缀。
	x, err = JSONToXML(`{"outer":{"":1,"😀":2," ":3}}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	j, err = XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	outer, ok := decodeConvAny(t, j).(map[string]any)["outer"].(map[string]any)
	if !ok || len(outer) != 3 {
		t.Fatalf("nested duplicate keys merged/lost: %s\n%s", j, x)
	}
	// 同一输入重复生成时后缀稳定一致。
	x2, err := JSONToXML(src)
	if err != nil {
		t.Fatal(err)
	}
	if rootXML != x2 {
		t.Fatalf("sanitized suffix is not deterministic:\n%s\n---\n%s", rootXML, x2)
	}
}

// --- INI: 空 section 名 / 冲突 / 引号值尾随垃圾 ---

func TestINIEmptySectionNamesRoundTrip(t *testing.T) {
	src := `{"":{"a":1},"a":{"":{"b":2}},"empty":{}}`
	ini, err := JSONToINI(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ini, `[""]`) || !strings.Contains(ini, `[a.""]`) || !strings.Contains(ini, `[empty]`) {
		t.Fatalf("empty section encoding:\n%s", ini)
	}
	back, err := INIToJSON(ini)
	if err != nil {
		t.Fatalf("empty section names should be readable back: %v\n%s", err, ini)
	}
	if got, want := decodeConvAny(t, back), decodeConvAny(t, src); !reflect.DeepEqual(got, want) {
		t.Fatalf("empty section roundtrip:\nini=%s\n got=%#v\nwant=%#v", ini, got, want)
	}
	// 直接解析显式引号空段也允许。
	j, err := INIToJSON("[\"\"]\na = 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := decodeConvAny(t, j), decodeConvAny(t, `{"":{"a":1}}`); !reflect.DeepEqual(got, want) {
		t.Fatalf("direct empty section: %s", j)
	}
}

func TestINIKeyConflictsReturnLocalizedError(t *testing.T) {
	cases := []struct{ name, src, path string }{
		{"scalar_then_section", "a=1\n[a]\nb=2\n", "a"},
		{"section_scalar_then_deeper_section", "[a]\nb=1\n[a.b]\nc=2\n", "a.b"},
		{"nested_scalar_section", "[a]\nx=1\n[a.x]\ny=2\n", "a.x"},
		{"deep_nested_conflict", "[a.b]\nx=1\n[a]\nb=2\n", "a.b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := INIToJSON(c.src)
			if err == nil {
				t.Fatal("conflicting INI should error, not silently overwrite")
			}
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != "err.convert.ini_conflict" {
				t.Fatalf("want err.convert.ini_conflict, got %T %v", err, err)
			}
			zh := err.Error()
			en := i18n.FormatError(i18n.En, err)
			for _, text := range []string{zh, en} {
				if strings.Contains(text, "%!") || strings.Contains(text, "%v") {
					t.Fatalf("placeholder misuse: %q", text)
				}
			}
			if !strings.Contains(zh, c.path) || !strings.Contains(zh, "冲突") {
				t.Fatalf("zh conflict error lacks path/reason: %q", zh)
			}
			if !strings.Contains(en, c.path) || !strings.Contains(en, "conflict") {
				t.Fatalf("en conflict error malformed: %q", en)
			}
		})
	}
	// 同 section 重复出现（合法合并）不应误报冲突。
	j, err := INIToJSON("[a]\nx=1\n[a]\ny=2\n[b]\nz=3\n")
	if err != nil {
		t.Fatalf("repeated sections should merge: %v", err)
	}
	if got, want := decodeConvAny(t, j), decodeConvAny(t, `{"a":{"x":1,"y":2},"b":{"z":3}}`); !reflect.DeepEqual(got, want) {
		t.Fatalf("repeated section parse: %s", j)
	}
}

func TestINIQuotedValueTrailingJunkRejected(t *testing.T) {
	for _, src := range []string{
		"key = \"value\" junk\n",
		"key = 'value' junk\n",
		"key = \"value\"other\n",
		"key = 'value'other\n",
	} {
		out, err := INIToJSON(src)
		if err == nil {
			t.Fatalf("quoted value trailing junk should error, got %s", out)
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.convert.ini_line" {
			t.Fatalf("want err.convert.ini_line, got %T %v", err, err)
		}
		zh := err.Error()
		if strings.Contains(zh, "%!") || strings.Contains(zh, "%v") || !strings.Contains(zh, "第 1 行") {
			t.Fatalf("zh trailing-junk error malformed: %q", zh)
		}
		if en := i18n.FormatError(i18n.En, err); !strings.Contains(en, "line 1") {
			t.Fatalf("en trailing-junk error malformed: %q", en)
		}
	}
	// 闭合引号后的空白与 # / ; 行内注释仍允许。
	j, err := INIToJSON("a = \"x y\" ; comment\nb = 'z ; w' # tail\nc = \"q\"#tight\n")
	if err != nil {
		t.Fatalf("quoted value with trailing comment should pass: %v", err)
	}
	want := decodeConvAny(t, `{"a":"x y","b":"z ; w","c":"q"}`)
	if !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("quoted + comments parse: %s", j)
	}
}
