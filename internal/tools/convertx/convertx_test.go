package convertx

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONYAMLRoundTrip(t *testing.T) {
	src := `{"id":1,"name":"tol","tags":["a","b"],"nested":{"ok":true}}`
	y, err := JSONToYAML(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(y, "name: tol") {
		t.Fatalf("yaml: %s", y)
	}
	j, err := YAMLToJSON(y)
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	_ = json.Unmarshal([]byte(src), &a)
	if err := json.Unmarshal([]byte(j), &b); err != nil {
		t.Fatal(err)
	}
	if b["name"] != "tol" || a["name"] != "tol" {
		t.Fatalf("roundtrip: %s", j)
	}
	if _, err := YAMLToJSON("a: [1, 2"); err == nil {
		t.Fatal("bad yaml should error")
	}
}

func TestCSV(t *testing.T) {
	src := `[{"id":1,"name":"a,b"},{"id":2,"name":"c"}]`
	c, err := JSONToCSV(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c, `"a,b"`) {
		t.Fatalf("csv: %s", c)
	}
	j, err := CSVToJSON(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j, `"name": "a,b"`) || !strings.Contains(j, `"id": "2"`) {
		t.Fatalf("json: %s", j)
	}
	if _, err := JSONToCSV(`{"a":1}`); err == nil {
		t.Fatal("object root should error")
	}
	if _, err := JSONToCSV(`not json`); err == nil {
		t.Fatal("bad json should error")
	}
}

func TestJSONToSQL(t *testing.T) {
	out, err := JSONToSQL(`[{"id":1,"name":"O'Reilly","ok":true,"x":null}]`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "'O''Reilly'") || !strings.Contains(out, "NULL") || !strings.Contains(out, "TRUE") {
		t.Fatalf("sql: %s", out)
	}
}

func TestXMLRoundTrip(t *testing.T) {
	src := `{"user":{"id":1,"name":"tol","tags":["a","b"],"active":true,"note":"a < b & c"}}`
	x, err := JSONToXML(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(x, "<user>") || !strings.Contains(x, "&lt;") || !strings.Contains(x, "<tags>a</tags>") {
		t.Fatalf("xml: %s", x)
	}
	j, err := XMLToJSON(x)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j, `"name": "tol"`) || !strings.Contains(j, `"id": 1`) || !strings.Contains(j, `"active": true`) {
		t.Fatalf("json: %s", j)
	}
	if _, err := XMLToJSON("<a><b></a>"); err == nil {
		t.Fatal("bad xml should error")
	}
	if _, err := XMLToJSON(""); err == nil {
		t.Fatal("empty xml should error")
	}
	// 属性与重复元素
	j2, err := XMLToJSON(`<root kind="cfg"><item>1</item><item>2</item><name lang="zh">中文</name></root>`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j2, `"@kind": "cfg"`) || !strings.Contains(j2, `"@lang": "zh"`) || !strings.Contains(j2, `"#text": "中文"`) {
		t.Fatalf("attr json: %s", j2)
	}
	if _, err := JSONToXML(`{"bad":1}`); err != nil {
		t.Fatal(err)
	}
}

func TestINIRoundTrip(t *testing.T) {
	src := `{"host":"localhost","port":8080,"debug":true,"name":"a b","server":{"host":"0.0.0.0","tls":{"enabled":true}}}`
	ini, err := JSONToINI(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ini, "[server]") || !strings.Contains(ini, "[server.tls]") || !strings.Contains(ini, `name = "a b"`) {
		t.Fatalf("ini: %s", ini)
	}
	j, err := INIToJSON(ini)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j, `"port": 8080`) || !strings.Contains(j, `"host": "localhost"`) || !strings.Contains(j, `"enabled": true`) {
		t.Fatalf("json: %s", j)
	}
	// 注释、引号、冒号分隔、无 section
	j2, err := INIToJSON("# c\nkey: value\n[app]\npath = \"C:\\\\tmp\"\nnum='42'\nflag = no\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j2, `"key": "value"`) || !strings.Contains(j2, `"path": "C:\\tmp"`) || !strings.Contains(j2, `"num": "42"`) {
		t.Fatalf("json2: %s", j2)
	}
	if _, err := INIToJSON("bad line without sep"); err == nil {
		t.Fatal("bad ini should error")
	}
	if _, err := JSONToINI("[1,2]"); err == nil {
		t.Fatal("array root should error")
	}
}

func TestENVRoundTrip(t *testing.T) {
	src := `{"APP_NAME":"tol","PORT":8080,"DEBUG":true,"MSG":"hello world","EMPTY":null}`
	env, err := JSONToENV(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(env, "APP_NAME=tol") || !strings.Contains(env, `MSG="hello world"`) {
		t.Fatalf("env: %s", env)
	}
	j, err := ENVToJSON("# comment\nexport APP_NAME=tol\nPORT=8080\nMSG=\"hello\\nworld\"\nSINGLE='a b # c'\nINLINE=value # tail\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j, `"APP_NAME": "tol"`) || !strings.Contains(j, `"MSG": "hello\nworld"`) || !strings.Contains(j, `"SINGLE": "a b # c"`) || !strings.Contains(j, `"INLINE": "value"`) {
		t.Fatalf("json: %s", j)
	}
	if _, err := JSONToENV(`{"bad-key":"x"}`); err == nil {
		t.Fatal("bad env key should error")
	}
	if _, err := JSONToENV(`{"a":{"b":1}}`); err == nil {
		t.Fatal("nested env should error")
	}
}

func TestJSONTrailingContentRejected(t *testing.T) {
	for _, src := range []string{
		`{"a":1} trailing`,
		`{"a":1} {"b":2}`,
		`[1,2]  3`,
	} {
		if _, err := JSONToYAML(src); err == nil {
			t.Errorf("JSONToYAML(%q) should reject trailing content", src)
		}
		if _, err := JSONToCSV(src); err == nil {
			t.Errorf("JSONToCSV(%q) should reject trailing content", src)
		}
	}
}

func TestBigNumberPrecisionPreserved(t *testing.T) {
	const bigInt = "123456789012345678901234567890"
	const bigFloat = "9007199254740993.5"
	src := `[{"id":` + bigInt + `,"f":` + bigFloat + `}]`

	y, err := JSONToYAML(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(y, bigInt) || !strings.Contains(y, bigFloat) || strings.Contains(y, "e+") {
		t.Fatalf("yaml lost precision or quoted number:\n%s", y)
	}
	// yaml 输出里数字不能被加引号变成字符串
	if strings.Contains(y, `"`+bigInt+`"`) || strings.Contains(y, `"`+bigFloat+`"`) {
		t.Fatalf("yaml quoted big numbers:\n%s", y)
	}

	csvOut, err := JSONToCSV(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csvOut, bigInt) || !strings.Contains(csvOut, bigFloat) {
		t.Fatalf("csv lost precision:\n%s", csvOut)
	}

	sqlOut, err := JSONToSQL(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sqlOut, "VALUES ("+bigFloat+", "+bigInt+")") {
		t.Fatalf("sql lost precision or quoted numbers:\n%s", sqlOut)
	}

	if _, err := JSONToTOML(src); err == nil {
		t.Fatal("array root should fail TOML")
	}
	tomlOut, err := JSONToTOML(`{"id":` + bigInt + `,"f":` + bigFloat + `}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tomlOut, "id = "+bigInt) || !strings.Contains(tomlOut, "f = "+bigFloat) {
		t.Fatalf("toml lost precision:\n%s", tomlOut)
	}

	xmlOut, err := JSONToXML(`{"row":{"id":` + bigInt + `,"f":` + bigFloat + `}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xmlOut, "<id>"+bigInt+"</id>") || !strings.Contains(xmlOut, "<f>"+bigFloat+"</f>") {
		t.Fatalf("xml lost precision:\n%s", xmlOut)
	}
}
