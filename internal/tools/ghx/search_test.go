package ghx

import (
	"strings"
	"testing"
)

const searchJSON = `{
  "total_count": 2,
  "items": [
    {"full_name":"docmirror/dev-sidecar","description":"开发者边车","stargazers_count":25539,"language":"Vue","html_url":"https://github.com/docmirror/dev-sidecar"},
    {"full_name":"hunshcn/gh-proxy","description":"github release、archive以及项目文件的加速项目","stargazers_count":9125,"language":"Python","html_url":"https://github.com/hunshcn/gh-proxy"}
  ]
}`

const releasesJSON = `[
  {
    "tag_name": "v1.0.0",
    "name": "First Release",
    "published_at": "2024-01-01T00:00:00Z",
    "prerelease": false,
    "assets": [
      {"name":"app-setup.exe","size":52428800,"browser_download_url":"https://github.com/o/r/releases/download/v1.0.0/app-setup.exe"},
      {"name":"app.dmg","size":10485760,"browser_download_url":"https://github.com/o/r/releases/download/v1.0.0/app.dmg"}
    ]
  },
  {
    "tag_name": "v0.9.0-beta",
    "name": "",
    "published_at": "2023-12-01T00:00:00Z",
    "prerelease": true,
    "assets": []
  }
]`

func TestParseRepoSearch(t *testing.T) {
	repos, err := ParseRepoSearch([]byte(searchJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("repos=%d", len(repos))
	}
	if repos[0].FullName != "docmirror/dev-sidecar" || repos[0].Stars != 25539 {
		t.Errorf("repos[0]=%+v", repos[0])
	}
	if repos[1].Language != "Python" {
		t.Errorf("repos[1]=%+v", repos[1])
	}
}

func TestParseRepoSearchBad(t *testing.T) {
	if _, err := ParseRepoSearch([]byte("not json")); err == nil {
		t.Error("非法 JSON 应报错")
	}
}

func TestParseReleases(t *testing.T) {
	rels, err := ParseReleases([]byte(releasesJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 2 {
		t.Fatalf("releases=%d", len(rels))
	}
	if rels[0].TagName != "v1.0.0" || len(rels[0].Assets) != 2 {
		t.Errorf("rels[0]=%+v", rels[0])
	}
	if rels[0].Assets[0].Name != "app-setup.exe" || rels[0].Assets[0].Size != 52428800 {
		t.Errorf("asset=%+v", rels[0].Assets[0])
	}
	if !rels[1].Prerelease || len(rels[1].Assets) != 0 {
		t.Errorf("rels[1]=%+v", rels[1])
	}
}

func TestParseReleasesBad(t *testing.T) {
	if _, err := ParseReleases([]byte(`{"a":1}`)); err == nil {
		t.Error("非数组应报错")
	}
}

func TestSearchAPIURL(t *testing.T) {
	u := SearchAPIURL("dev sidecar 加速", 10, 2)
	if !strings.HasPrefix(u, "https://api.github.com/search/repositories?q=") {
		t.Errorf("url=%s", u)
	}
	if !strings.Contains(u, "per_page=10") || !strings.Contains(u, "page=2") || !strings.Contains(u, "sort=stars") {
		t.Errorf("url=%s", u)
	}
	if strings.Contains(u, " ") {
		t.Errorf("URL 不应含裸空格: %s", u)
	}
	// 中文关键字应被百分号编码
	if strings.Contains(u, "加速") {
		t.Errorf("中文未编码: %s", u)
	}
	// page < 1 归一化为第 1 页
	if !strings.Contains(SearchAPIURL("x", 10, 0), "page=1") {
		t.Error("page=0 应归一化为 1")
	}
}

func TestReleasesAPIURL(t *testing.T) {
	// 前后空白应被 TrimSpace
	if got := ReleasesAPIURL(" o/r "); got != "https://api.github.com/repos/o/r/releases?per_page=30" {
		t.Errorf("url=%q", got)
	}
}

func TestAPIURLVariants(t *testing.T) {
	api := SearchAPIURL("x", 10, 1)
	got := APIURLVariants(api)
	if len(got) != len(APIMirrors())+1 {
		t.Fatalf("variants=%d want %d", len(got), len(APIMirrors())+1)
	}
	if got[0] != api {
		t.Errorf("直连应排首: %s", got[0])
	}
	for i, m := range APIMirrors() {
		want := m + api
		if got[i+1] != want {
			t.Errorf("variants[%d]=%s want %s", i+1, got[i+1], want)
		}
	}
	all := map[string]bool{}
	for _, m := range Mirrors() {
		all[m] = true
	}
	for _, m := range APIMirrors() {
		if !all[m] {
			t.Errorf("API 镜像 %q 不在完整镜像清单中", m)
		}
	}
}

func TestAPIPaths(t *testing.T) {
	if got := APIPaths("https://api.github.com/repos/o/r/releases?per_page=30"); got != "/repos/o/r/releases?per_page=30" {
		t.Errorf("paths=%q", got)
	}
}

func TestBestMirror(t *testing.T) {
	probes := []MirrorProbe{
		{Base: "https://a/", MS: 300},
		{Base: "https://b/", MS: 120},
		{Base: "https://c/", MS: -1},
	}
	if got := BestMirror(probes); got != "https://b/" {
		t.Errorf("best=%s", got)
	}
	// 同延迟保持清单顺序（稳定排序）
	tie := []MirrorProbe{{Base: "https://x/", MS: 50}, {Base: "https://y/", MS: 50}}
	if got := BestMirror(tie); got != "https://x/" {
		t.Errorf("tie best=%s", got)
	}
	// 全部失败
	if got := BestMirror([]MirrorProbe{{Base: "https://z/", MS: -1}}); got != "" {
		t.Errorf("all-fail best=%s", got)
	}
}

func TestMirrorFallbacks(t *testing.T) {
	probes := []MirrorProbe{
		{Base: "https://a/", MS: 300},
		{Base: "https://b/", MS: 120},
		{Base: "https://c/", MS: -1},
	}
	got := MirrorFallbacks(probes)
	// 可用按延迟升序、失败垫底、探测清单外补内置清单
	want := []string{"https://b/", "https://a/", "https://c/"}
	want = append(want, Mirrors()...)
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	// 探测清单恰为内置清单时，不再补齐（无重复）
	built := make([]MirrorProbe, 0, len(Mirrors()))
	for i, m := range Mirrors() {
		built = append(built, MirrorProbe{Base: m, MS: (len(Mirrors()) - i) * 10})
	}
	got = MirrorFallbacks(built)
	if len(got) != len(Mirrors()) {
		t.Fatalf("built probes: %v", got)
	}
	if got[0] != Mirrors()[len(Mirrors())-1] {
		t.Errorf("最快镜像应排首: %v", got)
	}
	// 探测清单为空时补齐内置清单
	if got := MirrorFallbacks(nil); len(got) != len(Mirrors()) {
		t.Errorf("empty probes: %v", got)
	}
}

func TestHumanSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{512, "512 B"},
		{2048, "2.0 KB"},
		{52428800, "50.0 MB"},
		{1610612736, "1.5 GB"},
	}
	for _, c := range cases {
		if got := HumanSize(c.n); got != c.want {
			t.Errorf("HumanSize(%d)=%s want %s", c.n, got, c.want)
		}
	}
}

func TestAssetLine(t *testing.T) {
	a := Asset{Name: "app.dmg", Size: 10485760}
	if !strings.Contains(a.Line(), "app.dmg") || !strings.Contains(a.Line(), "10.0 MB") {
		t.Errorf("line=%s", a.Line())
	}
}
