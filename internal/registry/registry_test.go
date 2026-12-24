package registry

import (
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 做减法第二轮：9 个分组合并为 5 个，26 + 7 个拆页工具全部落在合法分组里；
// 后续新增的 Docker 镜像页（第 34 个）与网络扫描页（第 35 个）也登记在同一套
// 分组与双语名称里。
func TestRegistryFiveGroupsCoverAllTools(t *testing.T) {
	wantGroups := []string{"group.format", "group.text", "group.dev", "group.generate", "group.daily"}
	got := Groups()
	if len(got) != len(wantGroups) {
		t.Fatalf("groups = %v, want %v", got, wantGroups)
	}
	for i, g := range got {
		if g != wantGroups[i] {
			t.Fatalf("group[%d] = %q, want %q", i, g, wantGroups[i])
		}
	}
	if Count() != 35 {
		t.Fatalf("tool count = %d, want 35", Count())
	}
	valid := map[string]bool{}
	for _, g := range wantGroups {
		valid[g] = true
	}
	for _, e := range All() {
		if !valid[e.Group] {
			t.Errorf("tool %s has group %q outside the five groups", e.ID, e.Group)
		}
		if GroupOf(e.ID) != e.Group {
			t.Errorf("GroupOf(%s) mismatch", e.ID)
		}
		for _, lang := range []i18n.Lang{i18n.ZhHans, i18n.En} {
			for _, key := range []string{e.NameKey, e.SummaryKey} {
				if tr := i18n.T(lang, key); tr == key {
					t.Errorf("%s lacks %s text for %s", lang, key, e.ID)
				}
			}
		}
	}
	for _, g := range wantGroups {
		if len(ByGroup(g)) == 0 {
			t.Errorf("group %s is empty", g)
		}
		if tr := i18n.T(i18n.ZhHans, g); tr == g {
			t.Errorf("group %s lacks a name", g)
		}
	}
	for _, id := range []string{"urlparams", "cidr", "snowflake", "cron", "datecalc", "password", "md5crack"} {
		if _, ok := Get(id); !ok {
			t.Errorf("split tool %s not registered", id)
		}
	}
	if HasGroup("group.media") || HasGroup("group.net") || HasGroup("group.time") || HasGroup("group.flow") {
		t.Fatal("obsolete groups must be gone")
	}
}
