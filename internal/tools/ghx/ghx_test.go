package ghx

import (
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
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
		if m.Base == "" || !strings.HasSuffix(m.Base, "/") {
			t.Errorf("镜像 Base 异常: %+v", m)
		}
		if !strings.HasPrefix(m.URL, m.Base) {
			t.Errorf("URL 应以 Base 开头: %+v", m)
		}
	}
	// 自定义前缀：Custom 标记 + Base 记录（名称不含任何语言字面量）
	links, err = Accelerate("o/r", "https://my.mirror.example")
	if err != nil {
		t.Fatal(err)
	}
	last := links[len(links)-1]
	if !last.Custom {
		t.Error("自定义镜像应标记 Custom")
	}
	if last.Base != "https://my.mirror.example/" || last.URL != "https://my.mirror.example/https://github.com/o/r" {
		t.Errorf("自定义前缀: %+v", last)
	}
	if last.Name != "my.mirror.example" {
		t.Errorf("自定义镜像名: %s", last.Name)
	}
	// git 配置命令应可基于自定义 Base 生成
	cmds := GitConfigCommands(last.Base)
	if len(cmds) != 3 || !strings.Contains(cmds[0], `"https://my.mirror.example/https://github.com/"`) {
		t.Errorf("自定义 Base 的配置命令: %v", cmds)
	}
}

func TestParseRepoDotGitPath(t *testing.T) {
	// 仅 owner/repo 两段：.git 视为 clone 后缀剥离，Original 同步规范化
	l, err := Parse("https://github.com/o/r.git")
	if err != nil {
		t.Fatal(err)
	}
	if l.Original != "https://github.com/o/r" || l.Repo != "r" {
		t.Errorf("got %+v", l)
	}
	// 带深路径：仓库段 .git 可能是仓库名本身，保留原样
	l, err = Parse("https://github.com/o/r.git/info/refs")
	if err != nil {
		t.Fatal(err)
	}
	if l.Repo != "r.git" || l.Path != "info/refs" {
		t.Errorf("got %+v", l)
	}
	l, err = Parse("https://github.com/o/my.repo.git")
	if err != nil {
		t.Fatal(err)
	}
	if l.Repo != "my.repo" {
		t.Errorf("repo=%q", l.Repo)
	}
}

func TestParseReleaseSegmentMatch(t *testing.T) {
	// 文件名含 releases/download 字样但不是 release 路径 → 仍是 repo
	l, err := Parse("https://github.com/o/r/blob/main/docs/releases/download.md")
	if err != nil {
		t.Fatal(err)
	}
	if l.Kind == KindRelease {
		t.Errorf("误判为 release: %+v", l)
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

func TestIsGitHubHost(t *testing.T) {
	if !IsGitHubHost("github.com") || !IsGitHubHost("raw.githubusercontent.com") {
		t.Error("GitHub 系域名应命中")
	}
	if IsGitHubHost("example.com") {
		t.Error("非 GitHub 域名不应命中")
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

func fixBGHXKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

func TestFixBParseAssetHosts(t *testing.T) {
	cases := []struct {
		in   string
		path string
		orig string
	}{
		{
			"https://avatars.githubusercontent.com/u/123?v=4",
			"u/123",
			"https://avatars.githubusercontent.com/u/123?v=4",
		},
		{
			"https://objects.githubusercontent.com/github-production-release-asset-2e65be/123/456?X-Amz-Algorithm=AWS4",
			"github-production-release-asset-2e65be/123/456",
			"https://objects.githubusercontent.com/github-production-release-asset-2e65be/123/456?X-Amz-Algorithm=AWS4",
		},
	}
	for _, c := range cases {
		l, err := Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if l.Kind != KindAsset {
			t.Errorf("Parse(%q) kind = %q, want asset", c.in, l.Kind)
		}
		if l.Owner != "" || l.Repo != "" {
			t.Errorf("Parse(%q) must not invent owner/repo: owner=%q repo=%q", c.in, l.Owner, l.Repo)
		}
		if l.Path != c.path || l.Original != c.orig {
			t.Errorf("Parse(%q) = %+v; want path=%q original=%q", c.in, l, c.path, c.orig)
		}
		if l.Kind.Label() != "gh.kind_asset" || !i18n.HasKey(i18n.ZhHans, l.Kind.Label()) || !i18n.HasKey(i18n.En, l.Kind.Label()) {
			t.Errorf("asset label key missing translation: %q", l.Kind.Label())
		}
		// 前缀镜像仍可用于非仓库资源：镜像 + 原始完整 URL（保留查询串）。
		links, err := Accelerate(c.in, "https://my.mirror.example")
		if err != nil {
			t.Fatalf("Accelerate(%q): %v", c.in, err)
		}
		last := links[len(links)-1]
		if !last.Custom || last.URL != "https://my.mirror.example/"+c.orig {
			t.Errorf("asset accelerate = %+v", last)
		}
		if links[0].URL != Mirrors()[0]+c.orig {
			t.Errorf("builtin mirror URL = %q", links[0].URL)
		}
	}
	// 空路径不是可加速资源链接。
	if _, err := Parse("https://avatars.githubusercontent.com/"); err == nil {
		t.Fatal("empty avatar path should error")
	} else {
		fixBGHXKey(t, err, "err.ghx.not_github")
	}
}

func TestFixBAccelerateCustomPrefixValidation(t *testing.T) {
	bad := []string{
		"my.mirror.example",                 // 缺少 scheme
		"ftp://mirror.example/",             // 非 http(s)
		"https://",                          // 缺少 host
		"https:///only-path",                // 缺少 host
		"https://mirror.example/a b",        // 空格
		"https://mirror.example/a\tb",       // 制表符
		"https://mirror.example/a\nb",       // 换行
		"https://mirror.example/\"",         // 双引号破坏 git 配置片段
		"https://mirror.example/'",          // 单引号
		"https://mirror.example/`whoami`",   // 反引号
		"https://mirror.example/$HOME",      // shell 变量展开
		"https://mirror.example/a\\b",       // 反斜杠
		"https://mirror.example/?q=1",       // 查询串
		"https://mirror.example/#frag",      // 片段
		"https://user:pass@mirror.example/", // 用户信息
		"javascript:alert(1)",               // 非 http(s)
		"https://mirror.example/a;rm -rf /", // 空白 + 元字符
		"https://mirror.example/a|cat",      // 管道符
	}
	for _, cp := range bad {
		_, err := Accelerate("https://github.com/o/r", cp)
		fixBGHXKey(t, err, "err.ghx.custom_prefix")
	}
	// 合法前缀：前后空白被 trim；缺少结尾 / 时自动补全；支持端口与路径。
	links, err := Accelerate("https://github.com/o/r", "  https://mirror.example:8443/gh  ")
	if err != nil {
		t.Fatal(err)
	}
	last := links[len(links)-1]
	if !last.Custom || last.Base != "https://mirror.example:8443/gh/" {
		t.Fatalf("custom base = %q (%+v)", last.Base, last)
	}
	if last.URL != "https://mirror.example:8443/gh/https://github.com/o/r" {
		t.Fatalf("custom URL = %q", last.URL)
	}
	if links2, err := Accelerate("o/r", "http://mirror.example/"); err != nil || links2[len(links2)-1].Base != "http://mirror.example/" {
		t.Fatalf("http prefix: links=%+v err=%v", links2, err)
	}
	// 空自定义前缀保持原有行为（不追加自定义项）。
	if plain, err := Accelerate("o/r", "   "); err != nil || len(plain) != len(Mirrors()) {
		t.Fatalf("blank custom prefix: len=%d err=%v", len(plain), err)
	}
}
