package regexx

import (
	"strings"
	"testing"
)

func TestPCREFindAndReplace(t *testing.T) {
	// 正向/负向断言与反向引用是 RE2 不支持的语法
	if _, err := Find(`(?<=foo)\d+`, "foo123 bar456"); err == nil {
		t.Fatal("RE2 should reject lookbehind")
	}
	res, err := FindOpt(`(?<=foo)\d+`, "foo123 bar456", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 1 || res.Matches[0].Text != "123" || res.Matches[0].Index != 3 {
		t.Fatalf("lookbehind match=%+v", res)
	}
	// 负向断言
	res, err = FindOpt(`foo(?!\d)`, "foo1 foo bar", true)
	if err != nil || len(res.Matches) != 1 || res.Matches[0].Index != 5 {
		t.Fatalf("negative lookahead: %+v %v", res, err)
	}
	// 反向引用 + 命名分组
	res, err = FindOpt(`(?<word>\w+)\s+\k<word>`, "hello hello world", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 1 || res.Matches[0].Text != "hello hello" {
		t.Fatalf("backref: %+v", res)
	}
	if len(res.Matches[0].Groups) == 0 || res.Matches[0].Groups[0].Name != "word" || res.Matches[0].Groups[0].Value != "hello" {
		t.Fatalf("named group: %+v", res.Matches[0].Groups)
	}
	// 替换
	out, err := ReplaceOpt(`(\w+)-(\w+)`, "a-b c-d", "$2_$1", true)
	if err != nil || out != "b_a d_c" {
		t.Fatalf("replace=%q %v", out, err)
	}
	// 无效表达式给出本地化错误
	if _, err := FindOpt(`(?<=a`, "a", true); err == nil || !strings.Contains(err.Error(), "PCRE") {
		t.Fatalf("bad pcre err=%v", err)
	}
	// 无名分组按顺序编号，命名分组保留名称
	res, err = FindOpt(`(\w+)=(\d+)`, "a=1", true)
	if err != nil || len(res.Matches) != 1 || len(res.Matches[0].Groups) != 2 || res.Matches[0].Groups[0].Name != "" || res.Matches[0].Groups[0].Value != "a" || res.Matches[0].Groups[1].Value != "1" {
		t.Fatalf("unnamed groups: %+v %v", res, err)
	}
}
