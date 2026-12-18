package convertx

import (
	"strings"
	"testing"
)

func TestJSONToTOML(t *testing.T) {
	src := `{
	  "title": "TOL",
	  "enabled": true,
	  "ratio": 1.5,
	  "count": 3,
	  "tags": ["json", "tool"],
	  "owner": {"name": "dev", "contact": {"email": "a@b.c"}},
	  "items": [{"id": 1, "name": "a"}, {"id": 2, "name": "b"}]
	}`
	out, err := JSONToTOML(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`title = "TOL"`,
		`enabled = true`,
		`ratio = 1.5`,
		`tags = ["json", "tool"]`,
		"[owner]",
		`name = "dev"`,
		"[owner.contact]",
		`email = "a@b.c"`,
		"[[items]]",
		`id = 1`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// 字符串转义
	out, err = JSONToTOML(`{"s":"line1\nline2 \"q\" \\"}`)
	if err != nil || !strings.Contains(out, `s = "line1\nline2 \"q\" \\"`) {
		t.Fatalf("escape: %q %v", out, err)
	}
	if _, err := JSONToTOML(`[1,2]`); err == nil {
		t.Fatal("array root should error")
	}
}

func TestQueryConvert(t *testing.T) {
	src := `{"q":"tol toolbox","lang":"zh","user":{"name":"dev"},"tags":["go","json"]}`
	q, err := JSONToQuery(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"q=tol+toolbox", "lang=zh", "user[name]=dev", "tags[0]=go", "tags[1]=json"} {
		if !strings.Contains(q, want) {
			t.Fatalf("missing %q in %q", want, q)
		}
	}
	j, err := QueryToJSON(q)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"q": "tol toolbox"`, `"name": "dev"`, `"go"`, `"json"`} {
		if !strings.Contains(j, want) {
			t.Fatalf("missing %q in:\n%s", want, j)
		}
	}
	// 完整 URL 也能解析，重复键合并为数组
	j, err = QueryToJSON("https://example.com/p?a=1&a=2&b=3#frag")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(j, `"a": [`) || !strings.Contains(j, `"1"`) || !strings.Contains(j, `"b": "3"`) {
		t.Fatalf("url parse: %s", j)
	}
	// 空 / 无参数报错
	if _, err := QueryToJSON("https://example.com/path"); err == nil {
		t.Fatal("no query should error")
	}
	if _, err := JSONToQuery(`["a"]`); err == nil {
		t.Fatal("array root should error")
	}
}
