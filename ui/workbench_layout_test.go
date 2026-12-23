package ui

import (
	"math"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
)

// 2026-12-23 布局反馈回归：所有铺满页的工具区（模式、选项、次要输入、示例 / 清空 / 运行、
// 提示）都在输入框上方；下方输入框与结果框顶边、底边对齐（同一 Row 内的等宽列 + 同一
// 栏头 Row），不再出现工具栏挂在输入框下面、右栏比左栏高出一截的情况。
func TestWorkbenchToolbarAboveAndPanesAligned(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	tt := mgo.NewTester(a.View, 1186, 836)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }

	type pageCase struct {
		id, input, control string
		fill               func()
	}
	pages := []pageCase{
		{"json", "json.aria", "json.jq_run", func() {
			a.jsonIn.Set(`{"b":2,"a":1}`)
			a.runJSON("format")
		}},
		{"escape", "escape.aria", "common.run", func() {
			a.escIn.Set(sampleEscaped)
			a.runEscape("unescape")
		}},
		{"convert", "convert.aria", "common.run", func() {
			a.convIn.Set(`{"b":2,"a":1}`)
			a.runConvert("to_yaml")
		}},
		{"text", "text.aria", "common.run", func() {
			a.textIn.Set("hello world")
			a.applyText("upper")
		}},
		{"compose", "compose.input_aria", "compose.to_run", func() {
			a.compIn.Set("services:\n  web:\n    image: nginx\n")
			a.runCompose("to_run")
		}},
		{"cert", "cert.aria", "cert.parse", func() {
			a.certIn.Set(certx.Sample())
			a.runCert(false)
		}},
		{"jwt", "jwt.aria", "jwt.decode", func() {
			a.jwtIn.Set("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c")
			a.runJWT("decode")
		}},
		{"regex", "regex.input_aria", "regex.find", func() {
			a.rePattern.Set(`(\w+)@(\w+)\.com`)
			a.reInput.Set("a@example.com")
			a.runRegex("find")
		}},
	}
	for _, p := range pages {
		a.selected.Set(p.id)
		p.fill()
		tt.Frame()
		tt.Frame()
		in, ok := tt.Find(tr(p.input))
		if !ok {
			t.Fatalf("%s: main input %q not found", p.id, tr(p.input))
		}
		ctl, ok := tt.Find(tr(p.control))
		if !ok {
			t.Fatalf("%s: toolbar control %q not found", p.id, tr(p.control))
		}
		if ctl.Y+ctl.H > in.Y+0.5 {
			t.Fatalf("%s: toolbar %q is not above the input: control=%v input=%v", p.id, tr(p.control), ctl, in)
		}
		// 有只读视图的结果框（json / escape / convert / text / compose 的结果 tab）：
		// 与左侧输入编辑器同高、同顶边，并且在右半边。
		if view, ok := tt.Find(tr("common.result_region")); ok {
			if math.Abs(float64(view.Y-in.Y)) > 1 || math.Abs(float64(view.H-in.H)) > 1 {
				t.Fatalf("%s: input and result boxes are not aligned: input=%v result=%v", p.id, in, view)
			}
			if view.X <= in.X+in.W/2 {
				t.Fatalf("%s: result box not on the right: input=%v result=%v", p.id, in, view)
			}
		}
	}
}

// 空结果不是右栏一片空白：空态写在有描边的结果面板里（与左输入框同形），位于右半栏并
// 在输入框的纵向范围里居中，不再出现「结果」标题下悬着一块无框空地与图标的情况。
func TestEmptyResultStateSitsInRightPane(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("convert")
	a.clearConvert()
	tt := mgo.NewTester(a.View, 1184, 801)
	defer tt.Close()
	tt.Frame()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	hint, ok := tt.Find(tr("convert.empty_hint"))
	if !ok {
		t.Fatalf("empty hint not found: %s", testerTexts(tt))
	}
	in, ok := tt.Find(tr("convert.aria"))
	if !ok {
		t.Fatal("convert input not found")
	}
	if hint.X <= in.X+in.W/2 {
		t.Fatalf("empty hint should sit in the right pane: input=%v hint=%v", in, hint)
	}
	if hint.Y <= in.Y || hint.Y+hint.H >= in.Y+in.H {
		t.Fatalf("empty hint should be vertically inside the aligned result panel range: input=%v hint=%v", in, hint)
	}
}
