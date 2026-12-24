package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 手机视口（390×844）逐页核对：主输入框与「清空」按钮都完整落在视口内，没有横向溢出
// （§2.7.4）。覆盖所有改用自绘输入框与「分段 + 运行」行的页面。
func TestMobileViewportKeepsMainInputsInside(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	tt := mgo.NewTester(a.View, 390, 844)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	pages := map[string]string{
		"home": "home.aria", "json": "json.aria", "escape": "escape.aria", "convert": "convert.aria",
		"base": "base.aria", "urlparams": "escape.query_aria", "text": "text.aria", "naming": "naming.aria",
		"regex": "regex.pattern_aria", "net": "net.url_aria", "cidr": "net.cidr_aria", "jwt": "jwt.aria",
		"time": "time.aria", "snowflake": "time.snow_aria", "cron": "time.cron_aria", "hash": "hash.aria",
		"md5crack": "hash.crack_aria", "qr": "qr.aria", "cert": "cert.aria", "compose": "compose.input_aria",
		"recipe": "recipe.input_aria", "crypto": "crypto.hmac_msg_aria", "unit": "unit.value", "color": "color.input_aria",
	}
	const width = 390.0
	for id, ariaKey := range pages {
		a.navigate(id)
		tt.Frame()
		label := tr(ariaKey)
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("%s: main input %q not found", id, label)
			continue
		}
		if r.X < 0 || r.X+r.W > width+0.5 {
			t.Errorf("%s: input %q overflows the viewport: x=%.0f w=%.0f (viewport %.0f)", id, label, r.X, r.W, width)
		}
		// 有「清空」按钮的页面，按钮也必须在视口内。
		if clear := tr("common.clear"); tt.HasExactText(clear) {
			if cr, ok := tt.Find(clear); ok && (cr.X < 0 || cr.X+cr.W > width+0.5) {
				t.Errorf("%s: clear button overflows the viewport: x=%.0f w=%.0f", id, cr.X, cr.W)
			}
		}
		if run := tr("common.run"); tt.HasExactText(run) {
			if rr, ok := tt.Find(run); ok && (rr.X < 0 || rr.X+rr.W > width+0.5) {
				t.Errorf("%s: run button overflows the viewport: x=%.0f w=%.0f", id, rr.X, rr.W)
			}
		}
	}

	// 英文 390 宽 JWT 工具条的标签更长：补上可见标签 / 按钮都要完整落在视口内的检查。
	// （第二轮复核：新增的「Verify alg」曾把 Load sample 挤出右缘。）
	b := NewApp("ux-test")
	b.lang.Set(i18n.En)
	b.dark.Set(false)
	b.suppressHis = true
	ttEn := mgo.NewTester(b.View, 390, 844)
	defer ttEn.Close()
	trEn := func(key string, args ...any) string { return i18n.T(i18n.En, key, args...) }
	b.navigate("jwt")
	ttEn.Frame()
	for _, key := range []string{"jwt.verify_alg", "jwt.decode", "jwt.verify", "common.fill_sample", "common.clear"} {
		label := trEn(key)
		r, ok := ttEn.Find(label)
		if !ok {
			t.Errorf("en jwt: toolbar item %q not found", label)
			continue
		}
		if r.X < 0 || r.X+r.W > width+0.5 {
			t.Errorf("en jwt: toolbar item %q overflows the viewport: x=%.0f w=%.0f", label, r.X, r.W)
		}
	}
}
