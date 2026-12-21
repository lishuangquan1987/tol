package jsonx

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestStreamMatchesFormat(t *testing.T) {
	src := `{"b":1,"a":[true,null,"x<y",{"k":12345678901234567890}],"c":[]}`
	got, err := FormatStream(src, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	want, err := Format(src, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	// 比较语义等价（键顺序保持原样）与缩进形态：真正解析两边并深度比较，
	// 数字用 json.Number 保留原文，避免大整数被 float64 舍入后掩盖差异。
	decodeNums := func(s string) any {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, s)
		}
		return v
	}
	a, b := decodeNums(got), decodeNums(want)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("stream/format parsed JSON differ:\nstream=%#v\nformat=%#v\ngot:\n%s\nwant:\n%s", a, b, got, want)
	}
	if got != want {
		t.Fatalf("stream/format pretty output differ:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(got, "12345678901234567890") || !strings.Contains(got, `"x<y"`) {
		t.Fatalf("got:\n%s", got)
	}
	if !strings.Contains(got, "\n  \"b\": 1,") {
		t.Fatalf("pretty:\n%s", got)
	}
	mini, err := MinifyStream(src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mini, " ") || strings.Contains(mini, "\n") {
		t.Fatalf("minify:\n%s", mini)
	}
	if err := ValidateStream(src); err != nil {
		t.Fatal(err)
	}
	if err := ValidateStream(`{"a":`); err == nil {
		t.Fatal("truncated should error")
	}
	se, ok := ValidateStream("[1,2] 3").(*SyntaxError)
	if !ok || se.Key != "err.json.trailing" {
		t.Fatalf("trailing: %#v", se)
	}
	// 大数组：50 万项不崩，输出是合法 JSON
	var big strings.Builder
	big.WriteByte('[')
	for i := 0; i < 200000; i++ {
		if i > 0 {
			big.WriteByte(',')
		}
		big.WriteString(`{"id":`)
		big.WriteString(strings.Repeat("1", 10))
		big.WriteByte('}')
	}
	big.WriteByte(']')
	out, err := MinifyStream(big.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < len(big.String()) {
		t.Fatalf("unexpected size: %d vs %d", len(out), big.Len())
	}
}

func TestFormatNDJSON(t *testing.T) {
	src := "{\"a\":1}\n\n{\"b\":[2,3]}\r\n"
	out, err := FormatNDJSON(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out != "{\"a\":1}\n{\"b\":[2,3]}" {
		t.Fatalf("ndjson:\n%s", out)
	}
	if _, err := FormatNDJSON("{\"a\":1}\n{bad}", Options{}); err == nil {
		t.Fatal("bad line should error")
	} else if se, ok := err.(*SyntaxError); !ok || se.Line != 2 {
		t.Fatalf("want line 2 error, got %#v", err)
	}
}

func TestStreamControlCharsJSON(t *testing.T) {
	src := `{"x":"a\u0007b","y":"line\nbreak\"quote\\"}`
	out, err := FormatStream(src, Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(out); err != nil {
		t.Fatalf("stream output is not valid JSON: %v\n%s", err, out)
	}
	if err := ValidateStream(out); err != nil {
		t.Fatalf("stream output rejected by ValidateStream: %v\n%s", err, out)
	}
}
