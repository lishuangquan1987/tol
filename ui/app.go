// Package ui 是 TOL 的界面层：基于 MyGo v1.x 的保留模式 + 信号模型，
// 控件来自 mygo-antdesign v2。这里只做展示与交互，所有解析逻辑在 internal/tools。
package ui

import (
	"strings"
	"unicode/utf8"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/registry"
)

// pageHome 是「总览 · 粘贴即识别」页的 ID；其它页 ID 与 registry 中一致。
const pageHome = "home"

// App 持有全部跨页状态。MyGo v2 的视图只运行一次，可变状态都放在信号里。
type App struct {
	Version string

	dark     *mgo.Signal[bool]
	themeRev *mgo.Signal[int]
	selected *mgo.Signal[string]

	homeIn *mgo.Signal[string]

	// JSON 工作台
	jsonIn     *mgo.Signal[string]
	jsonOut    *mgo.Signal[string]
	jsonErr    *mgo.Signal[string]
	jsonJQ     *mgo.Signal[string]
	jsonIndent *mgo.Signal[int]
	jsonSort   *mgo.Signal[bool]
	jsonGen    *mgo.Signal[int] // 0 普通结果 / 1 Go 结构体 / 2 TS 接口

	// 转义与编解码
	escIn  *mgo.Signal[string]
	escOut *mgo.Signal[string]
	escErr *mgo.Signal[string]

	// 时间
	timeIn  *mgo.Signal[string]
	timeOut *mgo.Signal[string]
	snowIn  *mgo.Signal[string]
	snowOut *mgo.Signal[string]

	// 哈希与生成
	hashIn  *mgo.Signal[string]
	hashOut *mgo.Signal[string]
	uuidOut *mgo.Signal[string]
	pwLen   *mgo.Signal[float64]
	pwUpper *mgo.Signal[bool]
	pwLower *mgo.Signal[bool]
	pwDigit *mgo.Signal[bool]
	pwSym   *mgo.Signal[bool]
	pwNoAmb *mgo.Signal[bool]
	pwOut   *mgo.Signal[string]
	pwScore *mgo.Signal[string]

	// 正则
	rePattern *mgo.Signal[string]
	reInput   *mgo.Signal[string]
	reRepl    *mgo.Signal[string]
	reOut     *mgo.Signal[string]
	reErr     *mgo.Signal[string]

	// 文本对比
	diffA   *mgo.Signal[string]
	diffB   *mgo.Signal[string]
	diffOut *mgo.Signal[string]
	diffUni *mgo.Signal[string]
	diffSum *mgo.Signal[string]
}

// NewApp 构造应用状态。
func NewApp(version string) *App {
	return &App{
		Version: version,

		dark:     mgo.NewSignal(false),
		themeRev: mgo.NewSignal(0),
		selected: mgo.NewSignal(pageHome),

		homeIn: mgo.NewSignal(""),

		jsonIn:     mgo.NewSignal(""),
		jsonOut:    mgo.NewSignal(""),
		jsonErr:    mgo.NewSignal(""),
		jsonJQ:     mgo.NewSignal(""),
		jsonIndent: mgo.NewSignal(0),
		jsonSort:   mgo.NewSignal(false),
		jsonGen:    mgo.NewSignal(0),

		escIn:  mgo.NewSignal(""),
		escOut: mgo.NewSignal(""),
		escErr: mgo.NewSignal(""),

		timeIn:  mgo.NewSignal(""),
		timeOut: mgo.NewSignal(""),
		snowIn:  mgo.NewSignal(""),
		snowOut: mgo.NewSignal(""),

		hashIn:  mgo.NewSignal(""),
		hashOut: mgo.NewSignal(""),
		uuidOut: mgo.NewSignal(""),
		pwLen:   mgo.NewSignal(float64(16)),
		pwUpper: mgo.NewSignal(true),
		pwLower: mgo.NewSignal(true),
		pwDigit: mgo.NewSignal(true),
		pwSym:   mgo.NewSignal(true),
		pwNoAmb: mgo.NewSignal(false),
		pwOut:   mgo.NewSignal(""),
		pwScore: mgo.NewSignal(""),

		rePattern: mgo.NewSignal(""),
		reInput:   mgo.NewSignal(""),
		reRepl:    mgo.NewSignal(""),
		reOut:     mgo.NewSignal(""),
		reErr:     mgo.NewSignal(""),

		diffA:   mgo.NewSignal(""),
		diffB:   mgo.NewSignal(""),
		diffOut: mgo.NewSignal(""),
		diffUni: mgo.NewSignal(""),
		diffSum: mgo.NewSignal(""),
	}
}

// View 是窗口根视图。只运行一次；主题变化时整体重建根布局。
func (a *App) View() {
	a.applyTheme()
	mgo.DynamicOn(a.themeRev.Get, func(int) {
		a.root()
	})
}

func (a *App) applyTheme() {
	if a.dark.Peek() {
		ant.Apply(ant.Dark())
		return
	}
	ant.Apply(ant.Light())
}

func (a *App) toggleTheme() {
	a.dark.Set(!a.dark.Peek())
	a.applyTheme()
	a.themeRev.Set(a.themeRev.Peek() + 1)
}

// root 构建根布局：左侧固定侧栏 + 右侧顶栏与内容区。
func (a *App) root() {
	bg := ant.Light().BgLayout
	if a.dark.Peek() {
		bg = ant.Dark().BgLayout
	}
	mgo.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() {
		a.sidebar()
		mgo.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Background(bg)).Children(func() {
			a.topbar()
			mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				mgo.DynamicOn(a.selected.Get, func(id string) {
					a.page(id)
				})
			})
		})
	})
}

func (a *App) topbar() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	row := mgo.Row().Style(
		s.Width(s.Fill),
		s.Padding(t.Space(2), t.Space(5)),
		s.Gap(t.Space(3)),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	)
	row.Children(func() {
		ant.Paragraph("本地优先 · 不联网也能用 · 数据不出本机", ant.TextSecondary())
		mgo.Box().Style(s.Grow(1))
		label := "切换为暗色"
		if a.dark.Peek() {
			label = "切换为亮色"
		}
		ant.Button(label, ant.ButtonText(), ant.AriaLabel("切换主题"), ant.OnClick(a.toggleTheme))
		ant.Tag("v" + a.Version)
	})
}

func (a *App) sidebar() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	side := mgo.Column().Style(
		s.Width(t.Space(48)),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.Padding(t.Space(4), t.Space(3)),
		s.Gap(t.Space(2)),
		s.BorderWidth(1),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	side.Children(func() {
		ant.Title("TOL", ant.H4)
		ant.Paragraph("程序员日常工具箱", ant.TextSecondary())
		mgo.Divider()
		mgo.Dynamic(func() {
			sel := a.selected.Get()
			a.navItem(sel, pageHome, "总览 · 粘贴即识别")
			for _, g := range registry.Groups() {
				ant.Paragraph(g, ant.TextStrong())
				for _, e := range registry.ByGroup(g) {
					a.navItem(sel, e.ID, e.Name)
				}
			}
		})
	})
}

func (a *App) navItem(selected, id, label string) {
	opts := []ant.ControlOption{
		ant.Block(),
		ant.OnClick(func() { a.selected.Set(id) }),
	}
	if selected == id {
		opts = append(opts, ant.Primary())
	} else {
		opts = append(opts, ant.ButtonText())
	}
	ant.Button(label, opts...)
}

// page 根据选中的页 ID 渲染内容。
func (a *App) page(id string) {
	switch id {
	case "json":
		a.jsonPage()
	case "escape":
		a.escapePage()
	case "time":
		a.timePage()
	case "hash":
		a.hashPage()
	case "regex":
		a.regexPage()
	case "diff":
		a.diffPage()
	default:
		a.homePage()
	}
}

// openWith 把当前内容带到指定工具页并切换过去。
func (a *App) openWith(toolID, text string) {
	switch toolID {
	case "json":
		a.jsonIn.Set(text)
	case "escape":
		a.escIn.Set(text)
	case "time":
		a.timeIn.Set(text)
	case "hash":
		a.hashIn.Set(text)
	case "regex":
		a.reInput.Set(text)
	case "diff":
		a.diffA.Set(text)
	}
	a.selected.Set(toolID)
}

// copyText 把文本写入系统剪贴板（浏览器端需要用户手势，由按钮点击触发）。
func copyText(s string) {
	if s == "" {
		return
	}
	defer func() { _ = recover() }()
	mygo.Clipboard.WriteText(s)
}

// maxShowBytes 是界面里单块结果的最大展示长度；超出截断显示但复制仍为完整内容。
const maxShowBytes = 200 << 10

// clip 截断过长的展示文本（按 UTF-8 字符边界）。
func clip(s string) string {
	if len(s) <= maxShowBytes {
		return s
	}
	cut := maxShowBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "\n…（内容过长，已截断显示；复制按钮复制的是完整结果）"
}

// resultCard 渲染一个带「复制」按钮的结果卡片（读信号，随信号变化重建）。
func resultCard(title string, out *mgo.Signal[string]) {
	mgo.Dynamic(func() {
		val := out.Get()
		if strings.TrimSpace(val) == "" {
			return
		}
		ant.Card(title, func() {
			ant.CodeBlock(clip(val))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				ant.Button("复制结果", ant.ButtonText(), ant.OnClick(func() { copyText(out.Peek()) }))
			})
		})
	})
}
