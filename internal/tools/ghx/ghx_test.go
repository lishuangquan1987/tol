package ghx

import (
	"strings"
	"testing"
)

func TestParseRepo(t *testing.T) {
	cases := []struct {
		in    string
		kind  Kind
		owner string
		repo  string
		path  string
	}{
		{"https://github.com/golang/go", KindRepo, "golang", "go", ""},
		{"https://github.com/golang/go/tree/master/src", KindRepo, "golang", "go", "tree/master/src"},
		{"https://github.com/golang/go/blob/master/README.md", KindRepo, "golang", "go", "blob/master/README.md"},
		{"https://github.com/o/r/releases/download/v1.0/app.zip", KindRelease, "o", "r", "releases/download/v1.0/app.zip"},
		{"https://github.com/o/r.git", KindRepo, "o", "r", ""},
		{"git@github.com:o/r.git", KindRepo, "o", "r", ""},
		{"ssh://git@github.com/o/r", KindRepo, "o", "r", ""},
		{"o/r", KindRepo, "o", "r", ""},
		{"https://raw.githubusercontent.com/o/r/main/README.md", KindRaw, "o", "r", "main/README.md"},
		{"https://gist.github.com/user/abc123", KindGist, "user", "abc123", ""},
		{"https://codeload.github.com/o/r/zip/refs/heads/main", KindArchive, "o", "r", "zip/refs/heads/main"},
	}
	for _, c := range cases {
		l, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q) err=%v", c.in, err)
			continue
		}
		if l.Kind != c.kind || l.Owner != c.owner || l.Repo != c.repo || l.Path != c.path {
			t.Errorf("Parse(%q) = %+v; want kind=%s owner=%s repo=%s path=%q", c.in, l, c.kind, c.owner, c.repo, c.path)
		}
	}
}

func TestParseSSHOriginal(t *testing.T) {
	l, err := Parse("git@github.com:o/r.git")
	if err != nil {
		t.Fatal(err)
	}
	if !l.IsSSH {
		t.Error("ssh 形态应标记 IsSSH")
	}
	if l.Original != "https://github.com/o/r" {
		t.Errorf("Original=%q", l.Original)
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{
		"", "   ", "https://example.com/o/r", "ftp://github.com/o/r",
		"https://github.com/only-owner", "https://raw.githubusercontent.com/only/two",
		"://broken",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) 应报错", bad)
		}
	}
}

func TestAccelerate(t *testing.T) {
	links, err := Accelerate("https://github.com/o/r/releases/download/v1/app.zip", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != len(Mirrors()) {
		t.Fatalf("镜像数=%d", len(links))
	}
	for _, m := range links {
		want := m.URL
		if !strings.HasPrefix(want, "https://") || !strings.Contains(want, "https://github.com/o/r/releases/download/v1/app.zip") {
			t.Errorf("镜像 URL 异常: %s", m.URL)
		}
	}
	// 自定义前缀
	links, err = Accelerate("o/r", "https://my.mirror.example")
	if err != nil {
		t.Fatal(err)
	}
	last := links[len(links)-1]
	if last.URL != "https://my.mirror.example/https://github.com/o/r" {
		t.Errorf("自定义前缀: %s", last.URL)
	}
	if !strings.Contains(last.Name, "自定义") {
		t.Errorf("自定义镜像名: %s", last.Name)
	}
}

func TestAccelerateBad(t *testing.T) {
	if _, err := Accelerate("https://example.com/x", ""); err == nil {
		t.Error("非 GitHub 链接应报错")
	}
}

func TestGitConfigSnippet(t *testing.T) {
	s := GitConfigSnippet("https://ghfast.top/")
	for _, want := range []string{
		`git config --global url."https://ghfast.top/https://github.com/".insteadOf "https://github.com/"`,
		"--unset",
		"git clone https://ghfast.top/https://github.com/<owner>/<repo>.git",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("片段缺少 %q", want)
		}
	}
}

func TestHostsSources(t *testing.T) {
	srcs := HostsSources()
	if len(srcs) < 2 {
		t.Fatalf("hosts 源过少: %d", len(srcs))
	}
	for _, s := range srcs {
		if s.Raw == "" || s.Via == "" || s.Repo == "" {
			t.Errorf("源不完整: %+v", s)
		}
	}
}

func TestMirrorsUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range Mirrors() {
		if seen[m] {
			t.Errorf("镜像重复: %s", m)
		}
		seen[m] = true
	}
}

func TestKindLabel(t *testing.T) {
	if KindRepo.Label() == "" || KindRelease.Label() == "" {
		t.Error("KindLabel 不应为空")
	}
}
