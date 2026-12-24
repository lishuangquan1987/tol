package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestParseToolList(t *testing.T) {
	got := parseToolList(" json , qr, unknown, json ,, hash ", 3)
	want := []string{"json", "qr", "hash"}
	if len(got) != len(want) {
		t.Fatalf("parseToolList = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseToolList[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := parseToolList("   ", 3); got != nil {
		t.Fatalf("blank should return nil, got %v", got)
	}
	// limit 截断
	if got := parseToolList("json,escape,convert,hash", 2); len(got) != 2 || got[1] != "escape" {
		t.Fatalf("limit = %v", got)
	}
}

func TestToggleToolID(t *testing.T) {
	next, added := toggleToolID([]string{"qr", "hash"}, "json")
	if !added || strings.Join(next, ",") != "json,qr,hash" {
		t.Fatalf("add: added=%v next=%v", added, next)
	}
	next, added = toggleToolID([]string{"json", "qr", "hash"}, "qr")
	if added || strings.Join(next, ",") != "json,hash" {
		t.Fatalf("remove: added=%v next=%v", added, next)
	}
	// 取消收藏后重新收藏会排到最前
	next, added = toggleToolID(next, "hash")
	if added || strings.Join(next, ",") != "json" {
		t.Fatalf("remove hash: added=%v next=%v", added, next)
	}
	next, added = toggleToolID(next, "hash")
	if !added || strings.Join(next, ",") != "hash,json" {
		t.Fatalf("re-add: added=%v next=%v", added, next)
	}
}

func TestPushRecentID(t *testing.T) {
	list := []string{"json", "qr", "hash", "time"}
	got := pushRecentID(list, "hash", 3)
	if strings.Join(got, ",") != "hash,json,qr" {
		t.Fatalf("pushRecentID = %v", got)
	}
	// 新工具排最前并截断
	got = pushRecentID(got, "cert", 3)
	if strings.Join(got, ",") != "cert,hash,json" {
		t.Fatalf("pushRecentID new = %v", got)
	}
	// limit <= 0 使用默认上限
	got = pushRecentID(nil, "json", 0)
	if len(got) != 1 || got[0] != "json" {
		t.Fatalf("default limit = %v", got)
	}
}

func TestOrderToolIDs(t *testing.T) {
	all := []string{"json", "escape", "convert", "qr", "hash", "time"}
	favs := []string{"qr", "json"}
	recent := []string{"hash", "qr", "nope"}
	got := orderToolIDs(all, favs, recent)
	want := []string{"qr", "json", "hash", "escape", "convert", "time"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("orderToolIDs = %v, want %v", got, want)
	}
}

func TestRecentWithoutFavorites(t *testing.T) {
	got := recentWithoutFavorites([]string{"json", "qr", "hash"}, []string{"qr"})
	if strings.Join(got, ",") != "json,hash" {
		t.Fatalf("recentWithoutFavorites = %v", got)
	}
}

func TestQuickAccessRows(t *testing.T) {
	// 首次使用：收藏与最近都为空，返回常用推荐。
	favs, recent, suggested := quickAccessRows(nil, nil)
	if !suggested || len(favs) != 0 || strings.Join(recent, ",") != strings.Join(quickSuggested, ",") {
		t.Fatalf("empty: favs=%v recent=%v suggested=%v", favs, recent, suggested)
	}
	// 有收藏也有最近：最近行排除已在收藏行的工具，避免首页重复。
	favs, recent, suggested = quickAccessRows([]string{"json"}, []string{"json", "qr", "hash"})
	if suggested || strings.Join(favs, ",") != "json" || strings.Join(recent, ",") != "qr,hash" {
		t.Fatalf("mixed: favs=%v recent=%v suggested=%v", favs, recent, suggested)
	}
	// 最近全是已收藏工具：只显示收藏行，不回退到常用推荐。
	favs, recent, suggested = quickAccessRows([]string{"json"}, []string{"json"})
	if suggested || strings.Join(favs, ",") != "json" || len(recent) != 0 {
		t.Fatalf("all favorited: favs=%v recent=%v suggested=%v", favs, recent, suggested)
	}
	// 只有最近使用（尚未收藏）：收藏行为空，最近行保持原顺序。
	favs, recent, suggested = quickAccessRows(nil, []string{"qr", "json"})
	if suggested || len(favs) != 0 || strings.Join(recent, ",") != "qr,json" {
		t.Fatalf("recent only: favs=%v recent=%v suggested=%v", favs, recent, suggested)
	}
}

func TestCommandItemsOrderingAndActions(t *testing.T) {
	a := &App{
		lang:        mgo.NewSignal(i18n.ZhHans),
		selected:    mgo.NewSignal("json"),
		favRev:      mgo.NewSignal(0),
		recentRev:   mgo.NewSignal(0),
		favTools:    []string{"qr"},
		recentTools: []string{"hash", "qr"},
	}
	items := a.commandItems()
	ids := make([]string, 0, len(items))
	details := map[string]string{}
	for _, it := range items {
		ids = append(ids, it.ID)
		details[it.ID] = it.Detail
	}
	pos := func(id string) int {
		for i, x := range ids {
			if x == id {
				return i
			}
		}
		return -1
	}
	// 收藏的 qr 在最近使用的 hash 与其余工具之前
	if pos("nav:qr") < 0 || pos("nav:hash") < 0 || pos("nav:escape") < 0 {
		t.Fatalf("missing nav items: %v", ids)
	}
	if !(pos("nav:home") < pos("nav:qr") && pos("nav:qr") < pos("nav:hash") && pos("nav:hash") < pos("nav:escape")) {
		t.Fatalf("unexpected order: %v", ids)
	}
	if !strings.HasPrefix(details["nav:qr"], i18n.T(i18n.ZhHans, "common.group_favorites")) {
		t.Fatalf("favorite detail should be marked as favorite, got %q", details["nav:qr"])
	}
	if !strings.HasPrefix(details["nav:hash"], i18n.T(i18n.ZhHans, "common.group_recent")) {
		t.Fatalf("recent detail prefix = %q", details["nav:hash"])
	}
	// 当前工具页提供收藏切换与主操作；面板打开时 Ctrl+Enter 没有派发逻辑，
	// 因此主操作不再显示一个按了没反应的快捷键提示。
	if pos("action:fav") < 0 || pos("action:primary") < 0 {
		t.Fatalf("missing current-tool actions: %v", ids)
	}
	for _, it := range items {
		if it.ID == "action:primary" {
			if it.Shortcut.Key != 0 || it.Shortcut.Mods != 0 {
				t.Fatalf("primary action must not advertise an inactive shortcut: %+v", it.Shortcut)
			}
		}
	}
	// 切换收藏状态后标题变为“取消收藏当前工具”
	a.favTools = append([]string{"json"}, a.favTools...)
	a.favRev.Set(1)
	for _, it := range a.commandItems() {
		if it.ID == "action:fav" && it.Title != i18n.T(i18n.ZhHans, "common.cmd_fav_remove") {
			t.Fatalf("fav toggle title = %q", it.Title)
		}
	}
	// 首页不显示当前工具相关动作
	a.selected.Set(pageHome)
	for _, it := range a.commandItems() {
		if it.ID == "action:fav" || it.ID == "action:primary" {
			t.Fatalf("home should not expose %s", it.ID)
		}
	}
}

func TestHasPrimaryAction(t *testing.T) {
	for _, id := range []string{"json", "hash", "crypto", "barcode", "cert", "color", "base", "image", "github", "text"} {
		if !hasPrimaryAction(id) {
			t.Errorf("%s should have primary action", id)
		}
	}
	// 文本处理页有了「分段 + 运行」后主操作 = 执行当前选中的操作（此前无默认操作，不提供）。
	for _, id := range []string{"home", "settings", "shot", "unknown"} {
		if hasPrimaryAction(id) {
			t.Errorf("%s should not have primary action", id)
		}
	}
}
