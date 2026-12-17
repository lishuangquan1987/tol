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
