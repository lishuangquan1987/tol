//go:build !js

package ui

import (
	"os"
	"testing"
)

// TestDockerRealSearchAndTags 走真实网络验证镜像搜索与标签来源（1ms.run 优先，
// Docker Hub 回退）。默认跳过，只在显式设置环境变量时运行，避免 CI 依赖外网。
func TestDockerRealSearchAndTags(t *testing.T) {
	if os.Getenv("TOL_DOCKER_REAL_TEST") != "1" {
		t.Skip("set TOL_DOCKER_REAL_TEST=1 to search Docker Hub over the network")
	}
	page, err := searchDockerImages("nginx", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) == 0 || page.Total == 0 {
		t.Fatalf("search returned no items: %+v", page)
	}
	t.Logf("search: total=%d first=%s/%s official=%v pulls=%d", page.Total, page.Items[0].Namespace, page.Items[0].Name, page.Items[0].Official, page.Items[0].PullCount)
	nginxIdx := -1
	for i := range page.Items {
		if page.Items[i].Official && page.Items[i].Name == "nginx" {
			nginxIdx = i
			break
		}
	}
	if nginxIdx < 0 {
		t.Fatalf("official nginx not found in %d results", len(page.Items))
	}
	tags, err := fetchDockerTags(page.Items[nginxIdx], 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags.Tags) == 0 || tags.Total == 0 {
		t.Fatalf("tags returned no items: %+v", tags)
	}
	var hasLatest bool
	var names []string
	for _, tg := range tags.Tags {
		names = append(names, tg.Name)
		if tg.Name == "latest" {
			hasLatest = true
		}
	}
	t.Logf("tags: total=%d first=%v", tags.Total, names)
	if !hasLatest {
		t.Errorf("expected latest among tags: %v", names)
	}
}
