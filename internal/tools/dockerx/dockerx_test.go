package dockerx

import (
	"strings"
	"testing"
)

func TestMirrorsAndReferences(t *testing.T) {
	mirrors := Mirrors()
	if len(mirrors) < 4 {
		t.Fatalf("需要多个实测可用的 Docker 镜像站，got %d", len(mirrors))
	}
	seen := map[string]bool{}
	for _, m := range mirrors {
		if m == "" || strings.Contains(m, "://") || strings.Contains(m, "/") {
			t.Errorf("镜像站应只写主机名: %q", m)
		}
		if seen[m] {
			t.Errorf("镜像站重复: %q", m)
		}
		seen[m] = true
	}
	for _, want := range []string{"docker.1ms.run", "docker.m.daocloud.io", "docker.1panel.live"} {
		if !seen[want] {
			t.Errorf("缺少实测可用的镜像站 %q", want)
		}
	}
	official := Image{Registry: "docker.io", Namespace: "library", Name: "nginx", Official: true}
	if got := official.DisplayName(); got != "nginx" {
		t.Errorf("官方镜像显示名 = %q", got)
	}
	if got := official.CanonicalRef("1.27-alpine"); got != "nginx:1.27-alpine" {
		t.Errorf("官方镜像规范引用 = %q", got)
	}
	if got := official.MirrorRef("docker.1ms.run", "latest"); got != "docker.1ms.run/library/nginx:latest" {
		t.Errorf("官方镜像镜像站引用 = %q", got)
	}
	third := Image{Registry: "docker.io", Namespace: "bitnami", Name: "redis"}
	if got := third.DisplayName(); got != "bitnami/redis" {
		t.Errorf("第三方镜像显示名 = %q", got)
	}
	if got := third.CanonicalRef("7.2"); got != "bitnami/redis:7.2" {
		t.Errorf("第三方镜像规范引用 = %q", got)
	}
	if got := third.MirrorRef("docker.1ms.run/", "7.2"); got != "docker.1ms.run/bitnami/redis:7.2" {
		t.Errorf("第三方镜像镜像站引用 = %q", got)
	}
	otherReg := Image{Registry: "ghcr.io", Namespace: "o", Name: "r"}
	if got := otherReg.CanonicalRef("v1"); got != "ghcr.io/o/r:v1" {
		t.Errorf("其他 registry 引用 = %q", got)
	}
}

func TestParse1msSearch(t *testing.T) {
	body := `{"code":0,"data":{"total":4521,"list":[
		{"registry":"docker.io","namespace":"library","name":"nginx","description":"Official build of Nginx.","pull_count":13764024560,"star_count":21450,"is_official":true},
		{"registry":"docker.io","namespace":"bitnami","name":"redis","description":"Bitnami Redis","pull_count":12345678,"star_count":77,"is_official":false},
		{"registry":"docker.io","namespace":"library","name":"","description":"skip me"}
	]}}`
	page, err := Parse1msSearch([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 4521 || len(page.Items) != 2 {
		t.Fatalf("page = %+v", page)
	}
	img := page.Items[0]
	if img.DisplayName() != "nginx" || !img.Official || img.PullCount != 13764024560 || img.Stars != 21450 || img.Description == "" {
		t.Errorf("nginx image = %+v", img)
	}
	if page.Items[1].DisplayName() != "bitnami/redis" || page.Items[1].Official {
		t.Errorf("redis image = %+v", page.Items[1])
	}
	if _, err := Parse1msSearch([]byte(`{"code":1,"msg":"bad"}`)); err == nil {
		t.Error("code != 0 应报错")
	}
	if _, err := Parse1msSearch([]byte("not-json")); err == nil {
		t.Error("非法 JSON 应报错")
	}
}

func TestParseHubSearch(t *testing.T) {
	body := `{"count":9000,"results":[
		{"repo_name":"nginx","short_description":"Official build","star_count":21450,"pull_count":13764024560,"is_official":true},
		{"repo_name":"bitnami/redis","short_description":"Bitnami Redis","star_count":77,"pull_count":12345,"is_official":false}
	]}`
	page, err := ParseHubSearch([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 9000 || len(page.Items) != 2 {
		t.Fatalf("page = %+v", page)
	}
	nginx := page.Items[0]
	if nginx.Namespace != "library" || nginx.Name != "nginx" || !nginx.Official {
		t.Errorf("nginx = %+v", nginx)
	}
	redis := page.Items[1]
	if redis.Namespace != "bitnami" || redis.Name != "redis" || redis.Official {
		t.Errorf("redis = %+v", redis)
	}
	// 兼容 total 字段与 count 缺失。
	page2, err := ParseHubSearch([]byte(`{"total":3,"results":[]}`))
	if err != nil || page2.Total != 3 {
		t.Errorf("total fallback: %+v err=%v", page2, err)
	}
	page3, err := ParseHubSearch([]byte(`{"count":0,"results":[{"repo_name":"a/b"}]}`))
	if err != nil || page3.Total != 1 {
		t.Errorf("total should fall back to item count: %+v err=%v", page3, err)
	}
}

func TestParseTags(t *testing.T) {
	ms := `{"code":0,"data":{"total":1466,"list":[
		{"tag_name":"latest","full_size":999999,"last_updated":"2026-12-20T00:00:00Z","tag_last_pushed":"2026-12-19T00:00:00Z",
		 "images":[{"architecture":"amd64","os":"linux","size":63742048},{"architecture":"arm64","os":"linux","size":61000000}]},
		{"tag_name":"alpine","full_size":1234,"tag_last_pushed":"2026-12-18T00:00:00Z"}
	]}}`
	page, err := Parse1msTags([]byte(ms))
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1466 || len(page.Tags) != 2 {
		t.Fatalf("ms tags = %+v", page)
	}
	if page.Tags[0].Name != "latest" || page.Tags[0].Size != 63742048 {
		t.Errorf("latest tag should use linux/amd64 size: %+v", page.Tags[0])
	}
	if page.Tags[0].LastUpdated != "2026-12-20T00:00:00Z" || len(page.Tags[0].Archs) != 2 {
		t.Errorf("latest meta = %+v", page.Tags[0])
	}
	if page.Tags[1].LastUpdated != "2026-12-18T00:00:00Z" || page.Tags[1].Size != 1234 {
		t.Errorf("fallback fields = %+v", page.Tags[1])
	}
	if _, err := Parse1msTags([]byte(`{"code":5}`)); err == nil {
		t.Error("code != 0 应报错")
	}
	hub := `{"count":2,"results":[
		{"name":"latest","full_size":999,"last_updated":"2026-12-21T00:00:00Z","images":[{"architecture":"arm64","os":"linux","size":10}]},
		{"name":"slim","full_size":888,"last_updated":"2026-12-21T00:00:00Z","images":[{"architecture":"amd64","os":"linux","size":20}]}
	]}`
	hp, err := ParseHubTags([]byte(hub))
	if err != nil {
		t.Fatal(err)
	}
	if hp.Total != 2 || len(hp.Tags) != 2 || hp.Tags[1].Size != 20 || hp.Tags[0].Size != 999 {
		t.Errorf("hub tags = %+v", hp)
	}
	if _, err := ParseHubTags([]byte("oops")); err == nil {
		t.Error("非法 JSON 应报错")
	}
}

func TestURLBuilders(t *testing.T) {
	u := Search1msURL("nginx proxy", 2, 15)
	for _, want := range []string{"1ms.run/api/v1/registry/search?", "query=nginx+proxy", "page=2", "page_size=15", "registry=docker.io"} {
		if !strings.Contains(u, want) {
			t.Errorf("Search1msURL missing %q in %s", want, u)
		}
	}
	u = SearchHubURL("a b", 0, 0)
	for _, want := range []string{"hub.docker.com/v2/search/repositories/?"} {
		if !strings.Contains(u, want) {
			t.Errorf("SearchHubURL missing %q in %s", want, u)
		}
	}
	if !strings.Contains(u, "page=1") || !strings.Contains(u, "page_size=15") {
		t.Errorf("SearchHubURL should normalize page defaults: %s", u)
	}
	u = Tags1msURL("library/nginx", 1, 30)
	for _, want := range []string{"get_tags?", "repositories=library%2Fnginx", "registry=docker.io", "sort_by=last_updated"} {
		if !strings.Contains(u, want) {
			t.Errorf("Tags1msURL missing %q in %s", want, u)
		}
	}
	u = TagsHubURL("library/nginx", 1, 30)
	if !strings.Contains(u, "/v2/repositories/library/nginx/tags/?") || !strings.Contains(u, "ordering=last_updated") {
		t.Errorf("TagsHubURL = %s", u)
	}
}

func TestNormalizeRef(t *testing.T) {
	ok := map[string]string{
		"nginx":                          "nginx:latest",
		"nginx:1.27-alpine":              "nginx:1.27-alpine",
		"  bitnami/redis:7.2  ":          "bitnami/redis:7.2",
		"myorg/my_app:v1.0_rc1":          "myorg/my_app:v1.0_rc1",
		"localhost:5000/foo/bar":         "localhost:5000/foo/bar:latest",
		"docker.1ms.run/library/nginx:1": "docker.1ms.run/library/nginx:1",
		"127.0.0.1:5000/x:y":             "127.0.0.1:5000/x:y",
		"foo/bar--baz":                   "foo/bar--baz:latest",
	}
	for in, want := range ok {
		got, err := NormalizeRef(in)
		if err != nil || got != want {
			t.Errorf("NormalizeRef(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "   ", "Nginx", "nginx:", ":latest", "foo//bar", "/foo", "foo/",
		"foo bar", "nginx:bad tag", "nginx:latest:foo", "https://nginx:latest",
		"nginx@sha256:abc", "-bad", "foo/-bar",
		"nginx:" + strings.Repeat("a", 129),
		"nginx:tag;rm -rf /", "nginx:tag\nnext",
	}
	for _, in := range bad {
		if got, err := NormalizeRef(in); err == nil {
			t.Errorf("NormalizeRef(%q) should fail, got %q", in, got)
		}
	}
}

func TestHumanCount(t *testing.T) {
	cases := map[int64]string{0: "0", 999: "999", 1000: "1.0K", 123456: "123.5K", 1234567: "1.2M", 13764024560: "13.8B"}
	for n, want := range cases {
		if got := HumanCount(n); got != want {
			t.Errorf("HumanCount(%d) = %q want %q", n, got, want)
		}
	}
}
