package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/registry"
	"github.com/lishuangquan1987/tol/internal/tools/detect"
	"github.com/lishuangquan1987/tol/internal/tools/idgen"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

func zhTexts(tt *mgo.Tester) []string { return tt.Texts() }

// 7 个拆出的页面都能渲染，首页只显示 5 个分组标题（全收起），哈希页不再有密码 / 反查 / UUID。
func TestSplitPagesRenderAndSidebarShowsFiveGroups(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.favTools = nil
	a.navGroups = map[string]bool{}
	a.selected.Set(pageHome)
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()
	texts := strings.Join(zhTexts(tt), " | ")
	for _, g := range []string{"group.format", "group.text", "group.dev", "group.generate", "group.daily"} {
		if !strings.Contains(texts, tr(g)) {
			t.Fatalf("sidebar should list group %s: %s", g, texts)
		}
	}
	for _, gone := range []string{"group.media", "group.net", "group.time", "group.flow"} {
		if i18n.T(i18n.ZhHans, gone) != gone {
			t.Fatalf("obsolete group key %s still translated", gone)
		}
	}
	for _, id := range []string{"urlparams", "cidr", "snowflake", "cron", "datecalc", "password", "md5crack", "hash", "time", "net"} {
		a.selected.Set(id)
		tt.Frame()
		e, _ := registry.Get(id)
		name := tr(e.NameKey)
		if !tt.HasText(name) {
			t.Fatalf("page %s should render its title %q: %s", id, name, strings.Join(zhTexts(tt), " | "))
		}
	}
	// 哈希页只剩摘要：UUID 按钮 / 密码生成 / MD5 反查都不再出现。
	a.selected.Set("hash")
	tt.Frame()
	hashTexts := strings.Join(zhTexts(tt), " | ")
	for _, gone := range []string{tr("hash.gen_pw"), tr("hash.crack_local_run"), tr("hash.length")} {
		if strings.Contains(hashTexts, gone) {
			t.Fatalf("hash page must not carry %q anymore: %s", gone, hashTexts)
		}
	}
	// 密码页与反查页各自渲染。
	a.selected.Set("password")
	tt.Frame()
	if !tt.HasText(tr("hash.gen_pw")) || !tt.HasText(tr("hash.length")) {
		t.Fatalf("password page should carry the generator: %s", strings.Join(zhTexts(tt), " | "))
	}
	a.selected.Set("md5crack")
	tt.Frame()
	if !tt.HasText(tr("hash.crack_local_run")) {
		t.Fatalf("md5crack page should carry the lookup: %s", strings.Join(zhTexts(tt), " | "))
	}
	// 转义页与 URL 参数表分离；时间页与 Cron / 雪花 / 日期计算分离。
	a.selected.Set("escape")
	tt.Frame()
	if strings.Contains(strings.Join(zhTexts(tt), " | "), tr("escape.query_parse")) {
		t.Fatal("escape page must not carry the query table anymore")
	}
	a.selected.Set("urlparams")
	tt.Frame()
	if !tt.HasText(tr("escape.query_parse")) {
		t.Fatal("urlparams page should carry the query table")
	}
	a.selected.Set("time")
	tt.Frame()
	if strings.Contains(strings.Join(zhTexts(tt), " | "), tr("time.cron_btn")) {
		t.Fatal("time page must not carry cron anymore")
	}
}

// 首页识别 / openWith / 深链接把内容带到拆出的新页；ID 生成新增 UUID v4。
func TestSplitPagesRoutingAndUUIDv4(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	// CIDR 与 Cron 在首页被识别并带向新页。
	if res := detect.Detect("10.0.0.0/24"); res.Kind != detect.KindCIDR || res.Actions[0].ToolID != "cidr" {
		t.Fatalf("CIDR detect = %+v", res)
	}
	if res := detect.Detect("*/15 9-18 * * 1-5"); res.Kind != detect.KindCron || res.Actions[0].ToolID != "cron" {
		t.Fatalf("cron detect = %+v", res)
	}
	a.openWith("cidr", "192.168.1.0/24")
	if a.selected.Peek() != "cidr" || a.cidrInfo.Peek() == nil {
		t.Fatalf("openWith cidr: selected=%q info=%v", a.selected.Peek(), a.cidrInfo.Peek())
	}
	a.openWith("cron", "*/15 * * * *")
	if a.selected.Peek() != "cron" || a.cronOut.Peek() == "" {
		t.Fatalf("openWith cron: selected=%q out=%q", a.selected.Peek(), a.cronOut.Peek())
	}
	id, err := timex.EncodeSnowflake(time.UnixMilli(1700000000123), 1, 2, timex.DefaultSnowflake())
	if err != nil {
		t.Fatal(err)
	}
	a.openWith("snowflake", fmt.Sprintf("%d", id))
	if a.selected.Peek() != "snowflake" || a.snowOut.Peek() == "" {
		t.Fatalf("openWith snowflake: selected=%q out=%q", a.selected.Peek(), a.snowOut.Peek())
	}
	a.openWith("urlparams", "https://example.com/a?x=1&y=2")
	if a.selected.Peek() != "urlparams" || len(a.queryRows) != 2 || !strings.Contains(a.queryOut.Peek(), "x=1") {
		t.Fatalf("openWith urlparams: selected=%q rows=%d out=%q", a.selected.Peek(), len(a.queryRows), a.queryOut.Peek())
	}
	a.openWith("md5crack", "21232f297a57a5a743894a0e4a801fc3")
	if a.selected.Peek() != "md5crack" || a.crackIn.Peek() != "21232f297a57a5a743894a0e4a801fc3" {
		t.Fatalf("openWith md5crack: selected=%q in=%q", a.selected.Peek(), a.crackIn.Peek())
	}
	a.openWith("password", "ignored")
	if a.selected.Peek() != "password" {
		t.Fatalf("openWith password: %q", a.selected.Peek())
	}
	// 主操作快捷键覆盖新页。
	for _, id := range []string{"urlparams", "cidr", "snowflake", "cron", "datecalc", "password", "md5crack"} {
		if !hasPrimaryAction(id) {
			t.Errorf("new page %s should support the primary action", id)
		}
	}
	// ID 生成：UUID v4 可生成且格式正确（版本位 4、变体位 10xx）。
	ids, err := idgen.Generate(idgen.Options{Kind: idgen.UUIDv4, Count: 3})
	if err != nil || len(ids) != 3 {
		t.Fatalf("uuid v4 generate: %v %v", ids, err)
	}
	for _, u := range ids {
		if len(u) != 36 || u[14] != '4' || !(u[19] == '8' || u[19] == '9' || u[19] == 'a' || u[19] == 'b') {
			t.Fatalf("not a v4 UUID: %q", u)
		}
	}
	a.selected.Set("id")
	a.idKind.Set(string(idgen.UUIDv4))
	a.runID()
	rows := a.idRows.Peek()
	if rows == nil || len(*rows) != int(a.idCount.Peek()) {
		t.Fatalf("ID page should render v4 rows: %q", a.idOut.Peek())
	}
}
