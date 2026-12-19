package regexx

import (
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	r, err := Find(`(\w+)=(\d+)`, "a=1 b=22 c=333")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Matches) != 3 {
		t.Fatalf("matches=%d", len(r.Matches))
	}
	if r.Matches[1].Text != "b=22" || r.Matches[1].Groups[0].Value != "b" || r.Matches[1].Groups[1].Value != "22" {
		t.Fatalf("match1: %+v", r.Matches[1])
	}
	if r.Matches[0].Index != 0 {
		t.Fatalf("index=%d", r.Matches[0].Index)
	}
}

func TestFindNamedGroup(t *testing.T) {
	r, err := Find(`(?P<key>\w+)=(?P<val>\w+)`, "x=y")
	if err != nil {
		t.Fatal(err)
	}
	if r.Matches[0].Groups[0].Name != "key" || r.Matches[0].Groups[1].Name != "val" {
		t.Fatalf("groups: %+v", r.Matches[0].Groups)
	}
}

func TestReplace(t *testing.T) {
	out, err := Replace(`(\d+)`, "a1b22", "[$1]")
	if err != nil {
		t.Fatal(err)
	}
	if out != "a[1]b[22]" {
		t.Fatalf("got %q", out)
	}
}

func TestErrors(t *testing.T) {
	if _, err := Find(`(`, "x"); err == nil || !strings.Contains(err.Error(), "正则语法错误") {
		t.Fatalf("err=%v", err)
	}
	if _, err := Find(``, "x"); err == nil {
		t.Fatal("空表达式应报错")
	}
	big := strings.Repeat("a", MaxInputBytes+1)
	if _, err := Find(`a`, big); err == nil {
		t.Fatal("超大输入应报错")
	}
}

func TestFindTruncatesZeroWidthMatches(t *testing.T) {
	input := strings.Repeat("a", MaxMatches+10)
	res, err := Find("x*", input)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Matches) != MaxMatches {
		t.Fatalf("RE2: truncated=%v matches=%d, want true/%d", res.Truncated, len(res.Matches), MaxMatches)
	}
	res, err = FindPCRE("x*", input)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Matches) != MaxMatches {
		t.Fatalf("PCRE: truncated=%v matches=%d, want true/%d", res.Truncated, len(res.Matches), MaxMatches)
	}
}
