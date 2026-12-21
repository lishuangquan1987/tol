package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// makeSums 生成与发布流程一致命名的 SHA256SUMS 内容与 name→hash 表。
func makeSums(version string) (string, map[string]string) {
	keys := []string{
		"darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64",
		"windows-amd64", "windows-arm64",
	}
	hashes := map[string]string{}
	var b strings.Builder
	for i, key := range keys {
		osName, arch, _ := strings.Cut(key, "-")
		ext := "tar.gz"
		if osName == "windows" {
			ext = "zip"
		}
		name := fmt.Sprintf("tol-%s-%s-%s.%s", version, osName, arch, ext)
		sha := fmt.Sprintf("%064x", 0xabc000+i+1)
		hashes[name] = sha
		// 发布流水线生成的 SHA256SUMS 为 "<hash>  <file>"（二进制模式可能带 *）。
		fmt.Fprintf(&b, "%s  %s\n", sha, name)
	}
	return b.String(), hashes
}

func writeSumsFile(t *testing.T, version string) (string, map[string]string) {
	t.Helper()
	text, hashes := makeSums(version)
	path := filepath.Join(t.TempDir(), "SHA256SUMS")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, hashes
}

func TestScoopManifestAutoupdate(t *testing.T) {
	const version = "0.5.0"
	const repo = "lishuangquan1987/tol"
	sumsPath, _ := writeSumsFile(t, version)
	out := t.TempDir()
	if err := run(version, sumsPath, out, repo, "https://lishuangquan1987.github.io/tol"); err != nil {
		t.Fatalf("run: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "bucket", "tol.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "{{") {
		t.Fatalf("rendered manifest still contains template placeholders:\n%s", raw)
	}
	var m struct {
		Version      string `json:"version"`
		Architecture map[string]struct {
			URL  string `json:"url"`
			Hash string `json:"hash"`
		} `json:"architecture"`
		Autoupdate struct {
			Architecture map[string]struct {
				URL  string `json:"url"`
				Hash struct {
					URL   string `json:"url"`
					Regex string `json:"regex"`
				} `json:"hash"`
			} `json:"architecture"`
		} `json:"autoupdate"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("rendered Scoop manifest is not valid JSON: %v\n%s", err, raw)
	}
	if m.Version != version {
		t.Fatalf("version = %q, want %q", m.Version, version)
	}
	// 当前版本的架构 URL / hash 保持按版本固定。
	for _, entry := range []struct{ key, asset string }{{"64bit", "amd64"}, {"arm64", "arm64"}} {
		arch := entry.key
		a := m.Architecture[arch]
		wantURL := fmt.Sprintf("https://github.com/%s/releases/download/v%s/tol-%s-windows-%s.zip", repo, version, version, entry.asset)
		if a.URL != wantURL {
			t.Errorf("%s current url = %q, want %q", arch, a.URL, wantURL)
		}
		if len(a.Hash) != 64 {
			t.Errorf("%s current hash = %q, want 64 hex chars", arch, a.Hash)
		}
	}

	// 自动更新 URL 必须用仓库根 releases/download/v$version/...，不能固定成
	// 当前版本（旧模板 URL_BASE 含 v{{VERSION}}）。
	next := "0.6.0"
	for _, entry := range []struct{ key, asset string }{{"64bit", "amd64"}, {"arm64", "arm64"}} {
		arch := entry.key
		au, ok := m.Autoupdate.Architecture[arch]
		if !ok {
			t.Fatalf("autoupdate architecture %q missing", arch)
		}
		wantURL := fmt.Sprintf("https://github.com/%s/releases/download/v$version/tol-$version-windows-%s.zip", repo, entry.asset)
		if au.URL != wantURL {
			t.Errorf("%s autoupdate url = %q, want %q", arch, au.URL, wantURL)
		}
		if strings.Contains(au.URL, version) || strings.Contains(au.URL, "{{") {
			t.Errorf("%s autoupdate url must use $version and repo placeholders, got %q", arch, au.URL)
		}
		// hash 从同版本 SHA256SUMS 提取：url 也必须用 $version，regex 命中对应架构行。
		wantSumsURL := fmt.Sprintf("https://github.com/%s/releases/download/v$version/SHA256SUMS", repo)
		if au.Hash.URL != wantSumsURL {
			t.Errorf("%s autoupdate hash url = %q, want %q", arch, au.Hash.URL, wantSumsURL)
		}
		if strings.Contains(au.Hash.URL, version) || strings.Contains(au.Hash.URL, "{{") {
			t.Errorf("%s autoupdate hash url must use $version, got %q", arch, au.Hash.URL)
		}
		if au.Hash.Regex == "" {
			t.Fatalf("%s autoupdate hash regex missing", arch)
		}
		// hash 提取正则不能依赖 Scoop 对 regex 做 $version 替换（部分 Scoop
		// 版本只替换 URL）：应直接锚定 SHA256SUMS 里任意版本的目标归档行。
		if strings.Contains(au.Hash.Regex, "$version") || strings.Contains(au.Hash.Regex, "{{") {
			t.Errorf("%s hash regex must not depend on $version / template placeholders: %q", arch, au.Hash.Regex)
		}
		re, err := regexp.Compile(au.Hash.Regex)
		if err != nil {
			t.Fatalf("%s hash regex not compilable (%q): %v", arch, au.Hash.Regex, err)
		}
		// 同一把正则必须对多个版本号（含预发布号）的 SHA256SUMS 生效，且不会
		// 命中另一个架构或 setup.exe 行。
		for _, v := range []string{next, "1.2.3-rc.1"} {
			sums, hashes := makeSums(v)
			sample := fmt.Sprintf("%064x  tol-setup-%s-windows-%s.exe\n", 0xdeadbeef, v, entry.asset) + sums
			matches := re.FindStringSubmatch(sample)
			if len(matches) < 2 {
				t.Fatalf("%s hash regex %q did not match %s SHA256SUMS:\n%s", arch, au.Hash.Regex, v, sample)
			}
			wantName := fmt.Sprintf("tol-%s-windows-%s.zip", v, entry.asset)
			if got, want := matches[1], hashes[wantName]; got != want {
				t.Errorf("%s extracted hash = %q, want %q (%s, version %s)", arch, got, want, wantName, v)
			}
			// 反向确认不会提取到另一个架构的 hash。
			otherArch := "arm64"
			if entry.asset == "arm64" {
				otherArch = "amd64"
			}
			otherHash := hashes[fmt.Sprintf("tol-%s-windows-%s.zip", v, otherArch)]
			if matches[1] == otherHash {
				t.Errorf("%s extracted the other architecture's hash (version %s)", arch, v)
			}
		}
	}
}

func TestBrewFormulaStillRendered(t *testing.T) {
	const version = "0.5.0"
	sumsPath, _ := writeSumsFile(t, version)
	out := t.TempDir()
	if err := run(version, sumsPath, out, "lishuangquan1987/tol", "https://lishuangquan1987.github.io/tol"); err != nil {
		t.Fatalf("run: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "Formula", "tol.rb"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "{{") {
		t.Fatalf("rendered formula still contains placeholders")
	}
	if !strings.Contains(string(raw), "/releases/download/v"+version+"/") {
		t.Errorf("formula URL base changed unexpectedly:\n%s", raw)
	}
}
