package convertx

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func decodeConvAny(t *testing.T, s string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("invalid JSON %q: %v", s, err)
	}
	return v
}

// assertSingleRootXML 确认输出是良构 XML 且只有一个根元素（可被 XMLToJSON 读取）。
func assertSingleRootXML(t *testing.T, x string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(x))
	depth, roots := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("generated XML is not well-formed: %v\n%s", err, x)
		}
		switch tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if roots != 1 {
		t.Fatalf("generated XML has %d root elements, want exactly 1:\n%s", roots, x)
	}
}

// --- Query string ↔ JSON ---

func TestQueryToJSONArraysAndNestedArrays(t *testing.T) {
	cases := []struct {
		name, query, wantJSON string
	}{
		{"array_leaf", "a[0]=x&a[1]=y", `{"a":["x","y"]}`},
		{"array_object", "a[0][b]=x&a[0][c]=y", `{"a":[{"b":"x","c":"y"}]}`},
		{"array_of_objects", "a[0][b]=x&a[1][b]=y", `{"a":[{"b":"x"},{"b":"y"}]}`},
		{"nested_array", "a[0][0]=x&a[0][1]=y", `{"a":[["x","y"]]}`},
		{"map_bracket", "user[name]=dev&user[role]=admin", `{"user":{"name":"dev","role":"admin"}}`},
		{"top_numeric_key_stays_object", "0=x&1=y", `{"0":"x","1":"y"}`},
		{"repeated_key_array", "a=1&a=2", `{"a":["1","2"]}`},
		{"sparse_array", "a[1]=y", `{"a":[null,"y"]}`},
		{"full_url_array", "https://example.com/p?a[0]=x&a[1]=y&b=z#frag", `{"a":["x","y"],"b":"z"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := QueryToJSON(c.query)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decodeConvAny(t, got), decodeConvAny(t, c.wantJSON)) {
				t.Fatalf("QueryToJSON(%q)\n got=%s\nwant=%s", c.query, got, c.wantJSON)
			}
		})
	}
}

func TestJSONQueryRoundTripStructurallyEqual(t *testing.T) {
	// 所有叶子都是字符串时 query 往返可无损还原结构（query 值本身是字符串）。
	src := `{"a":["x","y"],"nested":{"a":[{"b":"x"},{"b":"y"}]},"q":"tol toolbox","user":{"name":"dev","role":"admin"}}`
	q, err := JSONToQuery(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a[0]=x", "a[1]=y", "nested[a][0][b]=x", "nested[a][1][b]=y", "q=tol+toolbox", "user[name]=dev"} {
		if !strings.Contains(q, want) {
			t.Fatalf("JSONToQuery missing %q in %q", want, q)
		}
	}
	back, err := QueryToJSON(q)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decodeConvAny(t, src), decodeConvAny(t, back)) {
		t.Fatalf("roundtrip mismatch:\nsrc =%s\nquery=%s\nback=%s", src, q, back)
	}
}

// --- SQL escaping (MySQL default dialect) ---

func TestJSONToSQLEscapesBackslashesAndControls(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{`a\b`, `'a\\b'`},
		{`a\'b`, `'a\\''b'`},
		{"a\x00b", `'a\0b'`},
		{"a\nb", `'a\nb'`},
		{"a\rb", `'a\rb'`},
		{"a\x1ab", `'a\Zb'`},
		{`abc\`, `'abc\\'`}, // 末尾反斜杠必须成对，否则会转义闭合单引号
		{"O'Reilly", `'O''Reilly'`},
		{"line1\r\nline2", `'line1\r\nline2'`},
		{`quote " and 中文`, `'quote " and 中文'`},
	}
	for _, c := range cases {
		raw, err := json.Marshal([]map[string]any{{"s": c.value}})
		if err != nil {
			t.Fatal(err)
		}
		out, err := JSONToSQL(string(raw))
		if err != nil {
			t.Fatalf("%q: %v", c.value, err)
		}
		if want := "VALUES (" + c.want + ");"; !strings.Contains(out, want) {
			t.Errorf("JSONToSQL(%q) = %s, want substring %s", c.value, out, want)
		}
	}
	// 注入尝试：反斜杠 + 单引号不能被当成未转义引号逃逸（输出中引号数量应为偶数）。
	raw, _ := json.Marshal([]map[string]any{{"s": `x\' OR 1=1 -- `}})
	out, err := JSONToSQL(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if want := `VALUES ('x\\'' OR 1=1 -- ');`; !strings.Contains(out, want) {
		t.Fatalf("injection-relevant output = %s\nwant substring %s", out, want)
	}
	// 嵌套 JSON 值同样走字符串转义。
	out, err = JSONToSQL(`[{"tags":["a\\b"],"inner":{"q":"c\\d"}}]`)
	if err != nil {
		t.Fatal(err)
	}
	// JSON 文本中的反斜杠在 SQL 字面量里再次翻倍（值 a\b → JSON 文本 a\\b → SQL 文本 a\\\\b）。
	if !strings.Contains(out, `'["a\\\\b"]'`) || !strings.Contains(out, `'{"q":"c\\\\d"}'`) {
		t.Fatalf("nested JSON escaping: %s", out)
	}
}

// --- XML: 单键数组根 / 顶层与键数组往返 / 名称合法性 ---

func TestXMLSingleKeyArrayWrapsInSingleRoot(t *testing.T) {
	// 单键对象值是数组时不能再走单键快捷方式展开成多个根元素。
	x, err := JSONToXML(`{"items":["a","b"]}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	if strings.Count(x, "<root>") != 1 || strings.Count(x, "<items>") != 2 {
		t.Fatalf("keyed array XML shape unexpected:\n%s", x)
	}
	j, err := XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeConvAny(t, j)
	want := decodeConvAny(t, `{"root":{"items":["a","b"]}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keyed array roundtrip:\nxml=%s\n got=%s\nwant=%v", x, j, want)
	}

	// 键控的对象数组。
	x, err = JSONToXML(`{"users":[{"id":"u1"},{"id":"u2"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	if strings.Count(x, "<users>") != 2 {
		t.Fatalf("users array XML shape:\n%s", x)
	}
	j, err = XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	got = decodeConvAny(t, j)
	want = decodeConvAny(t, `{"root":{"users":[{"id":"u1"},{"id":"u2"}]}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("object array roundtrip:\nxml=%s\n got=%s\nwant=%v", x, j, want)
	}

	// 空数组也必须是单个合法根元素，而不是空输出。
	x, err = JSONToXML(`{"items":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	if _, err := XMLToJSON(x); err != nil {
		t.Fatalf("empty array wrapper should parse back: %v\n%s", err, x)
	}

	// 多键对象中的数组保持原有行为且仍为单根。
	x, err = JSONToXML(`{"tags":["a","b"],"n":1}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	j, err = XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	if want := decodeConvAny(t, `{"root":{"tags":["a","b"],"n":1}}`); !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("multi-key array roundtrip: %s", j)
	}
}

func TestXMLTopLevelArrayRoundTrip(t *testing.T) {
	x, err := JSONToXML(`[{"id":"u1"},{"id":"u2"}]`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	j, err := XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeConvAny(t, j)
	want := decodeConvAny(t, `{"root":{"item":[{"id":"u1"},{"id":"u2"}]}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("top-level array roundtrip:\nxml=%s\n got=%s\nwant=%v", x, j, want)
	}

	x, err = JSONToXML(`["a","b","c"]`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	j, err = XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	if want := decodeConvAny(t, `{"root":{"item":["a","b","c"]}}`); !reflect.DeepEqual(decodeConvAny(t, j), want) {
		t.Fatalf("top-level scalar array roundtrip: %s", j)
	}
}

func TestXMLNameSanitizesInvalidUnicodeButKeepsCJK(t *testing.T) {
	// 中文是合法 XML 名称，保持原样并可回读。
	x, err := JSONToXML(`{"你好":{"名字":"tol"}}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	if !strings.Contains(x, "<你好>") {
		t.Fatalf("CJK element name should be preserved:\n%s", x)
	}
	j, err := XMLToJSON(x)
	if err != nil {
		t.Fatalf("CJK XML should parse: %v", err)
	}
	if !strings.Contains(j, `"你好"`) || !strings.Contains(j, `"名字": "tol"`) {
		t.Fatalf("CJK roundtrip JSON: %s", j)
	}

	// emoji / 全角数字 / 零宽连接符不是 Go encoding/xml 接受的名称字符：
	// 旧实现直接输出 <😀> 等非法 XML，XMLToJSON 回读失败。
	src := `{"😀":1,"ok":2,"１２３":3,"a\u200db":4}`
	x, err = JSONToXML(src)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	for _, bad := range []string{"😀", "１２３", "\u200d"} {
		if strings.Contains(x, bad) {
			t.Fatalf("invalid XML name rune %q leaked into output:\n%s", bad, x)
		}
	}
	if _, err := XMLToJSON(x); err != nil {
		t.Fatalf("sanitized XML should roundtrip: %v\n%s", err, x)
	}
	// 单键 emoji 同样要能回读（sanitize 成合法名称）。
	x, err = JSONToXML(`{"😀":"smile"}`)
	if err != nil {
		t.Fatal(err)
	}
	assertSingleRootXML(t, x)
	if j, err := XMLToJSON(x); err != nil || !strings.Contains(j, `"smile"`) {
		t.Fatalf("single emoji key roundtrip: %q %v", j, err)
	}
}

// --- CSV: BOM / 重复表头 ---

func TestCSVStripsUTF8BOMAndRejectsDuplicateHeaders(t *testing.T) {
	j, err := CSVToJSON("\uFEFFid,name\r\n1,标本\r\n2,b\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(j, "\uFEFF") {
		t.Fatalf("BOM leaked into keys: %s", j)
	}
	got := decodeConvAny(t, j)
	want := decodeConvAny(t, `[{"id":"1","name":"标本"},{"id":"2","name":"b"}]`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BOM CSV roundtrip:\n got=%s\nwant=%v", j, want)
	}
	// 只有 BOM / 空白的输入应报空输入错误。
	if _, err := CSVToJSON("\uFEFF  \n"); err == nil {
		t.Fatal("BOM-only CSV should error")
	}

	// 重复表头会产生重复 JSON 键（静默丢列）：明确报错并本地化。
	_, err = CSVToJSON("a,a,b\n1,2,3\n")
	if err == nil {
		t.Fatal("duplicate headers should error")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.convert.csv_dup_header" {
		t.Fatalf("want err.convert.csv_dup_header, got %T %v", err, err)
	}
	for _, lang := range i18n.Langs() {
		text := i18n.FormatError(lang, err)
		if strings.Contains(text, "%!") || strings.Contains(text, "%v") || !strings.Contains(text, `"a"`) {
			t.Fatalf("%s duplicate-header error malformed: %q", lang, text)
		}
	}
	// 不同表头仍可正常解析。
	if _, err := CSVToJSON("a,b\n1,2\n"); err != nil {
		t.Fatal(err)
	}
}

// --- INI: 特殊键 / 行内注释 / null 与数组往返 / 占位符文案 ---

func TestINIRoundTripSpecialKeysNullAndArrays(t *testing.T) {
	src := `{
	  "a=b": 1,
	  "c:d": 2,
	  "e;f": 3,
	  "g#h": 4,
	  "#lead": 5,
	  ";semi": 6,
	  "q\"uote": 7,
	  "back\\slash": 8,
	  "line\nbreak": 9,
	  "space key": " padded ",
	  "empty": "",
	  "nil": null,
	  "arr": [1, "two", null, true, ["nested"], {"k": "v"}],
	  "emptyArr": [],
	  "arrStr": ["a # b", "x;y", "[lit]", "{\"q\":1}"],
	  "numstr": "123",
	  "boolstr": "true",
	  "jsonstr": "[1,2]",
	  "sec": {
	    "x=y": "v",
	    "sub.key": {"z": 10},
	    "a.b": {"c.d": 3},
	    "weird]sec": {"k": 1}
	  }
	}`
	ini, err := JSONToINI(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ini, `"a=b" = 1`) || !strings.Contains(ini, `nil = null`) || !strings.Contains(ini, `arr = [1,"two",null,true,["nested"],{"k":"v"}]`) {
		t.Fatalf("INI encoding shape:\n%s", ini)
	}
	back, err := INIToJSON(ini)
	if err != nil {
		t.Fatalf("INIToJSON failed: %v\n%s", err, ini)
	}
	got := decodeConvAny(t, back)
	want := decodeConvAny(t, src)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("INI roundtrip mismatch:\nini:\n%s\n got: %#v\nwant: %#v", ini, got, want)
	}
}

func TestINIInlineCommentsAndKeyParsing(t *testing.T) {
	ini := "# top comment\n" +
		"; another\n" +
		"key = value ; inline comment\n" +
		"quoted = \"a # b ; c\" ; tail comment\n" +
		"single = 'x ; y' # tail\n" +
		"hash = a#b\n" +
		"flag = true # tail\n" +
		"empty =\n" +
		"[sec] # section trailing comment\n" +
		"k:v ; c\n" +
		"\"a=b\" = 7\n" +
		"[\"weird]sec\"] # quoted section\n" +
		"x = 1\n"
	j, err := INIToJSON(ini)
	if err != nil {
		t.Fatalf("INI with comments failed: %v", err)
	}
	got := decodeConvAny(t, j)
	want := decodeConvAny(t, `{
	  "key": "value",
	  "quoted": "a # b ; c",
	  "single": "x ; y",
	  "hash": "a#b",
	  "flag": true,
	  "empty": "",
	  "sec": {"k": "v", "a=b": 7},
	  "weird]sec": {"x": 1}
	}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("INI comment parse:\n got=%#v\nwant=%#v", got, want)
	}
}

func TestINIInvalidLineAndPlaceholderErrors(t *testing.T) {
	cases := []struct {
		name, src string
		key       string
		lineNo    string
	}{
		{"bad_line", "ok = 1\nbad line without sep\n", "err.convert.ini_line", "2"},
		{"unclosed_section", "[unclosed\n", "err.convert.ini_line", "1"},
		{"section_trailing_junk", "[sec] junk\n", "err.convert.ini_line", "1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := INIToJSON(c.src)
			if err == nil {
				t.Fatal("invalid INI should error")
			}
			var ie *i18n.Error
			if !errors.As(err, &ie) || ie.Key != c.key {
				t.Fatalf("want %s, got %T %v", c.key, err, err)
			}
			zh := err.Error()
			en := i18n.FormatError(i18n.En, err)
			for _, text := range []string{zh, en} {
				if strings.Contains(text, "%!") || strings.Contains(text, "%v") {
					t.Fatalf("placeholder misuse in error: %q", text)
				}
			}
			if !strings.Contains(zh, "第 "+c.lineNo+" 行") || !strings.Contains(en, "line "+c.lineNo) {
				t.Fatalf("line number missing/misformatted: zh=%q en=%q", zh, en)
			}
		})
	}
}

func TestEnvironmentNestedAndXMLNoRootErrorsAreLocalized(t *testing.T) {
	_, err := JSONToENV(`{"OTHER":{"nested":1}}`)
	if err == nil {
		t.Fatal("nested env object should error")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.convert.env_nested_key" {
		t.Fatalf("want err.convert.env_nested_key, got %T %v", err, err)
	}
	for _, lang := range i18n.Langs() {
		text := i18n.FormatError(lang, err)
		if strings.Contains(text, "%!") || strings.Contains(text, "%v") || !strings.Contains(text, `"OTHER"`) {
			t.Fatalf("%s env_nested_key text malformed: %q", lang, text)
		}
	}

	// 只有注释 / 声明、没有根元素的 XML：使用专门的 no-root 文案，不能出现 %!v(MISSING)。
	_, err = XMLToJSON("  <!-- no root here -->\n<?xml version=\"1.0\"?>\n")
	if err == nil {
		t.Fatal("XML without root should error")
	}
	if !errors.As(err, &ie) || ie.Key != "err.convert.xml_no_root" {
		t.Fatalf("want err.convert.xml_no_root, got %T %v", err, err)
	}
	for _, lang := range i18n.Langs() {
		text := i18n.FormatError(lang, err)
		if strings.Contains(text, "%!") || strings.Contains(text, "%v") || strings.TrimSpace(text) == "" {
			t.Fatalf("%s xml_no_root text malformed: %q", lang, text)
		}
	}
	// 非法 XML 仍走 err.convert.xml，%v 被真实解析错误填充。
	_, err = XMLToJSON("<a><b></a>")
	if err == nil {
		t.Fatal("malformed XML should error")
	}
	if !errors.As(err, &ie) || ie.Key != "err.convert.xml" {
		t.Fatalf("want err.convert.xml, got %T %v", err, err)
	}
	for _, lang := range i18n.Langs() {
		text := i18n.FormatError(lang, err)
		if strings.Contains(text, "%!") || strings.Contains(text, "%v") || !strings.Contains(text, "XML") {
			t.Fatalf("%s xml parse error malformed: %q", lang, text)
		}
	}
}
