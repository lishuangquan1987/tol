package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 命令面板是高手通道：中英文、拼音全拼 / 首字母、常用别名都要能搜到对应工具，
// 且不随界面语言失效（英文界面搜中文、中文界面搜英文都能命中）。
func TestCommandPaletteFindsToolsByAliasAndPinyin(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.navigate("json")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	if err := tt.Click(tr("common.cmd_button")); err != nil {
		t.Fatalf("open palette: %v", err)
	}
	tt.Frame()
	search := func(q string) string {
		a.pal.Query.Set(q)
		tt.Frame()
		return testerTexts(tt)
	}
	cases := []struct{ query, want string }{
		{"timestamp", tr("tool.time.name")},   // 中文界面搜英文
		{"时间戳", tr("tool.time.name")},         // 中文
		{"shijianchuo", tr("tool.time.name")}, // 拼音全拼
		{"sjc", tr("tool.time.name")},         // 拼音首字母
		{"yaml", tr("tool.convert.name")},     // 英文别名
		{"geshihua", tr("tool.json.name")},    // JSON 格式化拼音
		{"regex", tr("tool.regex.name")},
		{"正则", tr("tool.regex.name")},
		{"base64", tr("tool.escape.name")},
		{"截图", tr("common.settings_nav")}, // 截图相关在设置页
		{"主题", tr("common.cmd_toggle_theme")},
		{"收藏", tr("common.cmd_fav_add")},
		{"uuid", tr("tool.id.name")},
		{"mima", tr("tool.password.name")}, // 密码 → 密码生成
	}
	for _, c := range cases {
		texts := search(c.query)
		if !tt.HasExactText(c.want) {
			t.Errorf("query %q should surface %q: %s", c.query, c.want, texts)
		}
	}
	// 英文界面搜中文同样命中（语言在构建时读取：换语言后用新的 Tester 打开）。
	tt.Close()
	a.pal.Open.Set(false)
	a.lang.Set(i18n.En)
	tt = mgo.NewTester(a.View, 1440, 1000)
	tt.Frame()
	if err := tt.Click(i18n.T(i18n.En, "common.cmd_button")); err != nil {
		t.Fatalf("open palette (en): %v", err)
	}
	texts := search("时间戳")
	if want := i18n.T(i18n.En, "tool.time.name"); !tt.HasExactText(want) {
		t.Errorf("english UI should match Chinese query 时间戳 → %q: %s", want, texts)
	}
	// 空查询：收藏与当前工具动作在前，其余按分组顺序。
	texts = search("")
	if !tt.HasExactText(i18n.T(i18n.En, "common.cmd_fav_add")) || !tt.HasExactText(i18n.T(i18n.En, "tool.json.name")) {
		t.Errorf("empty query should list actions and tools: %s", texts)
	}
	// 无结果时有提示。
	if texts = search("zzzzqqqq"); !tt.HasText(i18n.T(i18n.En, "common.cmd_empty")) {
		t.Errorf("no-result query should show the empty text: %s", texts)
	}
}
