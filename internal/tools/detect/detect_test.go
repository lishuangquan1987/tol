package detect

import (
	"encoding/base64"
	"testing"
)

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want Kind
	}{
		{"json", `{"a":1}`, KindJSON},
		{"array", `[1,2,3]`, KindJSON},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc", KindJWT},
		{"url", "https://example.com/a?b=1", KindURL},
		{"ts10", "1700000000", KindTimestamp},
		{"ts13", "1700000000123", KindTimestamp},
		{"base64", base64.StdEncoding.EncodeToString([]byte("hello world, this is tol")), KindBase64},
		{"escaped", `"a\nb"`, KindEscaped},
		{"text", "hello world", KindText},
		{"empty", "  ", KindText},
	}
	for _, c := range cases {
		got := Detect(c.in)
		if got.Kind != c.want {
			t.Errorf("%s: got %s (%s) want %s", c.name, got.Kind, got.HintKey, c.want)
		}
	}
}

func TestDetectBase64OfJSON(t *testing.T) {
	in := base64.StdEncoding.EncodeToString([]byte(`{"a":1}`))
	res := Detect(in)
	if res.Kind != KindBase64 {
		t.Fatalf("kind=%s", res.Kind)
	}
	if res.HintKey == "" || res.Actions[0].ToolID != "escape" {
		t.Fatalf("res=%+v", res)
	}
}

func TestDetectPlainTextActionsIncludeText(t *testing.T) {
	res := Detect("some plain text")
	if res.Kind != KindText {
		t.Fatalf("kind = %s", res.Kind)
	}
	found := false
	for _, act := range res.Actions {
		if act.ToolID == "text" && act.LabelKey == "detect.text.action_text" {
			found = true
		}
	}
	if !found {
		t.Fatalf("plain text actions should include text tool: %+v", res.Actions)
	}
}

func TestDetectGitHubShorthandDoesNotMislabelPlainText(t *testing.T) {
	hasGitHub := func(res Result) bool {
		for _, act := range res.Actions {
			if act.ToolID == "github" {
				return true
			}
		}
		return false
	}
	// 路径 / 日期 / 常见文本：不能标为 GitHub 链接，也不提供 GitHub 候选。
	for _, in := range []string{"src/main.go", "2026/12", "git@github.com:hello world", "git@github.com:owner"} {
		res := Detect(in)
		if res.Kind != KindText || hasGitHub(res) {
			t.Errorf("ambiguous input %q: kind=%s label=%s githubAction=%v, want plain text without github", in, res.Kind, res.LabelKey, hasGitHub(res))
		}
	}
	// 裸 owner/repo 有歧义：仍按纯文本识别，但保留可选 GitHub 动作。
	for _, in := range []string{"and/or", "a/b", "golang/go", "owner/repo"} {
		res := Detect(in)
		if res.Kind != KindText || res.LabelKey != "detect.text.label" || !hasGitHub(res) {
			t.Errorf("bare shorthand %q: kind=%s label=%s githubAction=%v, want text + github candidate", in, res.Kind, res.LabelKey, hasGitHub(res))
		}
	}
	// 无歧义形态（.git 后缀 / SSH）仍作为 GitHub 链接主结论。
	for _, in := range []string{"owner/repo.git", "git@github.com:owner/repo", "git@github.com:owner/repo.git", "ssh://git@github.com/owner/repo"} {
		res := Detect(in)
		if res.Kind != KindURL || res.LabelKey != "detect.github.label" || !hasGitHub(res) {
			t.Errorf("unambiguous GitHub ref %q: kind=%s label=%s githubAction=%v", in, res.Kind, res.LabelKey, hasGitHub(res))
		}
	}
	// 正常 https GitHub 链接保持 URL 主结论 + GitHub 动作。
	res := Detect("https://github.com/owner/repo")
	if res.Kind != KindURL || res.LabelKey != "detect.url.label" || !hasGitHub(res) {
		t.Errorf("https github URL: kind=%s label=%s githubAction=%v", res.Kind, res.LabelKey, hasGitHub(res))
	}
}
