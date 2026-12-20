package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/registry"
)

func TestCommandKeywordCoverage(t *testing.T) {
	for _, e := range registry.All() {
		kw, ok := toolKeywords[e.ID]
		if !ok || strings.TrimSpace(kw) == "" {
			t.Errorf("registry tool %q has no command palette keywords", e.ID)
			continue
		}
	}
	// 新加入 / 改动的动作词必须跨语言命中：中英文关键词均保留，避免切语言后搜不到。
	for id, wants := range map[string][]string{
		"home":     {"历史", "记录", "搜索", "history", "search", "lishi", "jilu"},
		"github":   {"搜索", "仓库", "分页", "api", "token", "sousuo", "cangku"},
		"shot":     {"快捷键", "热键", "hotkey", "kuaijiejian"},
		"settings": {"设置", "快捷键", "热键", "托盘", "hotkey", "tray"},
	} {
		kw, ok := toolKeywords[id]
		if !ok {
			if id == "settings" {
				// settings 不是 registry 工具，由命令面板附加项提供关键词。
				a := &App{
					lang:      mgo.NewSignal(i18n.ZhHans),
					selected:  mgo.NewSignal(pageHome),
					favRev:    mgo.NewSignal(0),
					recentRev: mgo.NewSignal(0),
				}
				items := a.commandItems()
				found := false
				for _, it := range items {
					if it.ID == "nav:"+pageSettings {
						found = true
						for _, want := range wants {
							if !strings.Contains(it.Keywords, want) {
								t.Errorf("nav:settings keywords missing %q: %q", want, it.Keywords)
							}
						}
					}
				}
				if !found {
					t.Errorf("commandItems missing nav:settings")
				}
				continue
			}
			t.Errorf("toolKeywords missing %q", id)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(kw, want) {
				t.Errorf("keywords for %q missing %q: %q", id, want, kw)
			}
		}
	}
}
