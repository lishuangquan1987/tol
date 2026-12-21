package convertx

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestINIUnicodeSurrogatePairDecode(t *testing.T) {
	got, err := INIToJSON("k = \"\\uD83D\\uDE00\"\n")
	if err != nil {
		t.Fatalf("INIToJSON surrogate pair: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("INI JSON output: %v (%s)", err, got)
	}
	if m["k"] != "😀" {
		t.Fatalf("surrogate pair decoded = %q, want 😀", m["k"])
	}
	// 孤立代理按替换字符处理，不产生非法 UTF-8。
	got, err = INIToJSON("k = \"\\uD83D\"\n")
	if err != nil {
		t.Fatalf("INIToJSON lone surrogate: %v", err)
	}
	m = nil
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("lone surrogate JSON: %v", err)
	}
	if m["k"] != "\uFFFD" {
		t.Fatalf("lone surrogate = %q, want U+FFFD", m["k"])
	}
}

func TestENVUnicodeWhitespaceRoundTrip(t *testing.T) {
	in := `{"A":"\u00a0x\u00a0","B":"\u000bx\u000b","C":"\u3000😀"}`
	env, err := JSONToENV(in)
	if err != nil {
		t.Fatalf("JSONToENV: %v", err)
	}
	back, err := ENVToJSON(env)
	if err != nil {
		t.Fatalf("ENVToJSON: %v", err)
	}
	var want, got map[string]any
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(back), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ENV roundtrip lost whitespace:\n env=%s\n got=%#v\nwant=%#v", env, got, want)
	}
	// 普通无首尾空白的值保持不加引号的简洁形式。
	env, err = JSONToENV(`{"A":"plain"}`)
	if err != nil || strings.TrimSpace(env) != "A=plain" {
		t.Fatalf("plain env = %q, %v", env, err)
	}
}
