package ui

import (
	"math"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/registry"
)

// mobileBreakpoint 是单栏布局的宽度阈值（CSS 像素 / DIP）：小于它时隐藏侧栏，
// 改为顶部栏 + 整屏导航，并收紧页面内边距，保证手机浏览器可用。
const mobileBreakpoint float32 = 900

// isMobile 报告当前是否使用移动端单栏布局。
func (a *App) isMobile() bool { return a.mobileNow }

// section 渲染页面的一级小节（工具页里替代 ant.Card）：标题贴列左边缘，内容紧随其后，
// 与同列的输入框 / 代码块共用一条网格线。卡片会内缩 24 DIP 的 padding，同一列里
// 「输入框贴边、卡片内容内缩」会出现两套左边缘；小节不再套卡片。
func (a *App) section(title string, body func()) {
	t := mgoUntrackTheme()
	col := mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2)))
	if title != "" {
		col.Children(func() { ant.Paragraph(title, ant.TextStrong()) })
	}
	// body 直接交给 Children（Children 再次调用会在已有内容后追加），而不是包进
	// 另一层闭包：mygo vet 据此确认调用方闭包里的信号读取仍处于构建 / Dynamic 作用域。
	col.Children(body)
}

// mgoUntrackTheme 返回当前主题（不跟踪信号，供布局度量使用）。
func mgoUntrackTheme() *mgo.Theme {
	return mgo.Untrack(mgo.Current().Theme)
}

// linkButton 是小节标题下方靠左的文字按钮（复制结果 / 填入示例等）：去掉水平内边距，
// 让文字与小节标题、代码块共用同一条左网格线；靠右的按钮仍用普通文字按钮，以盒子边缘对齐。
func (a *App) linkButton(label string, fn func()) mgo.Element {
	return ant.Button(label, ant.ButtonText(), ant.OnClick(fn)).Style(s.Padding(0, 0))
}

// copyFieldButton 是全应用统一的「复制」动作：图标 + 「复制」文字 + 调用方给的 aria-label。
// 此前结构化结果行用纯图标、结果卡用纯文字、首页 / 时间用小号文字三种样式，现在只此一种。
func (a *App) copyFieldButton(opts ...ant.ControlOption) mgo.Element {
	base := []ant.ControlOption{ant.ButtonText(), ant.ButtonIcon(ant.Copy)}
	return ant.Button(a.t("common.copy"), append(base, opts...)...)
}

// pageColumn 是页面内容列：移动端收紧内边距与间距，把宽度留给内容。
func (a *App) pageColumn(t *mgo.Theme) mgo.Element {
	if a.isMobile() {
		return mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Gap(t.Space(3)))
	}
	return mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(6)), s.Gap(t.Space(4)))
}

// textArea 渲染固定高度的多行输入：高度按行数一次定死，内容超出后在框内滚动
// （ant.TextAreaRows 只给外层 MinHeight，内层没有上界时会按段落数长高，粘一大段文本就把
// 页面撑到数屏）。外观与 ant.TextArea 一致（描边 / 圆角 / 悬停与聚焦主色描边 + 光环），
// 但自己持有内层 ui.TextArea：ant 的封装拿不到内层元素，而进入页面时的 AutoFocus
// 必须落在可聚焦的输入框上（聚焦外层容器不会传给输入框）。
func textArea(sig *mgo.Signal[string], rows int, ph, aria string, onChange func()) mgo.Element {
	if rows < 2 {
		rows = 2
	}
	t := mgoUntrackTheme()
	h := t.Space(2) + float32(rows)*float32(math.Round(float64(1.7*t.FontSize)))
	hover := ant.HoverColor(t, t.Accent)
	frame := mgo.Row().Style(
		s.Width(s.Fill), s.Height(h), s.Align(s.Stretch),
		s.Padding(t.Space(1), t.Space(3)-1),
		s.Radius(t.Radius), s.Background(t.Surface),
		s.BorderWidth(1), s.BorderColor(t.Border),
		s.Hover(s.BorderColor(hover)),
		s.FocusWithin(s.BorderColor(hover), s.Shadow(s.BoxShadow{Spread: 2, Color: hover.Alpha(0.1)})),
	)
	// 内层必须在 frame.Children 闭包里创建：MyGo 在构造时把元素挂到当前父容器，
	// 在外面创建会挂到页面列上，文字就画到框外。
	frame.Children(func() {
		ta := mgo.TextArea(sig)
		if ph != "" {
			ta = ta.Placeholder(ph)
		}
		if onChange != nil {
			ta = ta.OnChange(onChange)
		}
		var el mgo.Element = ta.Style(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0), s.Radius(0),
			s.Background(s.Palette.Surface), s.FontSize(t.FontSize),
			s.PlaceholderColor(t.TextMuted),
		)
		if aria != "" {
			el = el.Label(aria)
		}
		focusOnEnter(el)
	})
	return frame
}

// mainTextInput 渲染页面的「主单行输入框」：外观与 ant.TextInput 一致（32 高、描边 / 圆角 /
// 悬停与聚焦主色描边 + 光环），但自己持有内层 ui.TextInput，进入页面时能 AutoFocus。
// 只给各页第一个主输入用；次要字段（jq 表达式、查找替换等）仍用 ant.TextInput。
func mainTextInput(sig *mgo.Signal[string], ph, aria string, onChange func()) mgo.Element {
	t := mgoUntrackTheme()
	hover := ant.HoverColor(t, t.Accent)
	frame := mgo.Row().Style(
		s.Width(s.Fill), s.Height(t.Space(8)), s.Align(s.Stretch),
		s.Padding(0, t.Space(3)-1),
		s.Radius(t.Radius), s.Background(t.Surface),
		s.BorderWidth(1), s.BorderColor(t.Border),
		s.Hover(s.BorderColor(hover)),
		s.FocusWithin(s.BorderColor(hover), s.Shadow(s.BoxShadow{Spread: 2, Color: hover.Alpha(0.1)})),
	)
	frame.Children(func() {
		ti := mgo.TextInput(sig)
		if ph != "" {
			ti = ti.Placeholder(ph)
		}
		if onChange != nil {
			ti = ti.OnChange(onChange)
		}
		var el mgo.Element = ti.Style(
			s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
			s.FontSize(t.FontSize), s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Padding(0), s.Radius(0), s.Background(s.Palette.Surface),
			s.PlaceholderColor(t.TextMuted),
		)
		if aria != "" {
			el = el.Label(aria)
		}
		focusOnEnter(el)
	})
	return frame
}

// mutedInputFrame 是次要单行输入的统一外观：沿用 ant 的描边、悬停 / 聚焦主色反馈，
// 但内层固定用主题 TextMuted 作占位符颜色。ant 2.x 的 TextInput / PasswordInput
// 在内部把占位符固定成 Ink 25%（白底约 1.8:1），从外层 Style 改不到内层；这里直接
// 持有 MyGo 原生输入，才能像主输入一样做到约 6.8:1。
func mutedInputFrame(t *mgo.Theme, small bool) mgo.Element {
	h := t.Space(8)
	pad := t.Space(3) - 1
	if small {
		h = t.Space(6)
		pad = t.Space(2) - 1
	}
	hover := ant.HoverColor(t, t.Accent)
	return mgo.Row().Style(
		s.Width(s.Fill), s.Height(h), s.Align(s.Stretch), s.Gap(t.Space(1)),
		s.Padding(0, pad),
		s.Radius(t.Radius), s.Background(t.Surface),
		s.BorderWidth(1), s.BorderColor(t.Border),
		s.Hover(s.BorderColor(hover)),
		s.FocusWithin(s.BorderColor(hover), s.Shadow(s.BoxShadow{Spread: 2, Color: hover.Alpha(0.1)})),
	)
}

func mutedNativeInput(sig *mgo.Signal[string], ph, aria string, onChange, onSubmit func(), password func() bool) mgo.Element {
	t := mgoUntrackTheme()
	ti := mgo.TextInput(sig)
	if ph != "" {
		ti = ti.Placeholder(ph)
	}
	if onChange != nil {
		ti = ti.OnChange(onChange)
	}
	if onSubmit != nil {
		ti = ti.OnSubmit(onSubmit)
	}
	if password != nil {
		ti = ti.Password(password)
	}
	el := ti.Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinWidth(0), s.MinHeight(0),
		s.FontSize(t.FontSize), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Padding(0), s.Radius(0), s.Background(s.Palette.Surface),
		s.PlaceholderColor(t.TextMuted),
	)
	if aria != "" {
		el = el.Label(aria)
	}
	return el
}

// mutedTextInput 是无前后缀的次要单行输入框。
func mutedTextInput(sig *mgo.Signal[string], ph, aria string, small bool, onChange func()) mgo.Element {
	t := mgoUntrackTheme()
	frame := mutedInputFrame(t, small)
	frame.Children(func() {
		mutedNativeInput(sig, ph, aria, onChange, nil, nil)
	})
	return frame
}

// mutedPasswordInput 替代 ant.PasswordInput：保留密码遮盖、眼睛显隐按钮与 Enter
// 提交，只把占位符对比度换成主题次要文字色。
func mutedPasswordInput(sig *mgo.Signal[string], ph, aria, showLabel, hideLabel string, onSubmit func()) mgo.Element {
	t := mgoUntrackTheme()
	shown := mgo.NewSignal(false)
	frame := mutedInputFrame(t, false)
	frame.Children(func() {
		mutedNativeInput(sig, ph, aria, nil, onSubmit, func() bool { return !shown.Get() })
		mgo.Dynamic(func() {
			label := showLabel
			if shown.Get() {
				label = hideLabel
			}
			ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Eye),
				ant.AriaLabel(label), ant.OnClick(func() { shown.Set(!shown.Peek()) })).Style(s.Grow(0), s.NoShrink(true))
		})
	})
	return frame
}

// mutedSearchInput 替代 ant.SearchInput：保留输入框的提交回调与右侧主色搜索图标
// 按钮，占位符使用可读的 TextMuted。
func mutedSearchInput(sig *mgo.Signal[string], ph, aria, searchLabel string, onChange, onSubmit func()) mgo.Element {
	t := mgoUntrackTheme()
	frame := mutedInputFrame(t, false)
	frame.Children(func() {
		mutedNativeInput(sig, ph, aria, onChange, onSubmit, nil)
		if onSubmit != nil {
			ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Search),
				ant.AriaLabel(searchLabel), ant.OnClick(onSubmit)).Style(s.Grow(0), s.NoShrink(true))
		}
	})
	return frame
}

// pendingFocus 记录刚切到的页面：该页下一次构建时第一个主输入框自动获得焦点。
var pendingFocus struct {
	page   string
	mobile bool
}

// armFocusOnEnter 在切页时登记目标页（仅 UI 线程）。
func (a *App) armFocusOnEnter(id string) {
	pendingFocus.page, pendingFocus.mobile = id, a.isMobile()
}

// focusOnEnter 让「进入页面时第一个主输入框自动获得焦点」（§4.10 粘贴即用）：用户从侧栏 /
// 命令面板 / 首页识别切到工具页后直接 Ctrl+V 即可，不用再点一下输入框。只在 navigate
// 切页后的那次构建生效一次，主题 / 语言切换重建、输入过程中的重建都不抢焦点；手机端
// 不自动弹键盘。
func focusOnEnter(el mgo.Element) mgo.Element {
	if pendingFocus.page == "" || pendingFocus.mobile {
		return el
	}
	pendingFocus.page = ""
	return el.AutoFocus()
}

// codeBlockMaxLines 是结果区代码块的最大显示行数：超过时限高内部滚动并提供「展开全部」，
// 避免一份长结果把页面撑到数屏；复制按钮复制的仍是完整内容。
const (
	codeBlockMaxLines       = 24
	codeBlockSingleLineMax  = 6
	codeBlockMaxCharsOnLine = 240
)

// codeBlockOverflow 同时看行数和单行长度：SVG 等 minified 输出只有一行，单纯数换行
// 会让它绕过限高，把整页撑开。单行过长时用更矮的预览（默认 6 行高）并同样给展开入口。
func codeBlockOverflow(text string, maxLines int) bool {
	if strings.Count(text, "\n") >= maxLines {
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		if utf8.RuneCountInString(line) > codeBlockMaxCharsOnLine {
			return true
		}
	}
	return false
}

// codeBlock 渲染结果代码块：在行数 / 单行长度限制内原样显示；超过时限高滚动，
// 结果卡上方出现「展开全部」（结果变化后复位收起）。
func (a *App) codeBlock(text string) mgo.Element {
	return a.codeBlockLimited(text, codeBlockMaxLines)
}

func (a *App) codeBlockLimited(text string, maxLines int) mgo.Element {
	if maxLines < 1 {
		maxLines = 1
	}
	if !codeBlockOverflow(text, maxLines) {
		return ant.CodeBlock(text)
	}
	if strings.Count(text, "\n") < maxLines && maxLines > codeBlockSingleLineMax {
		// 单行超长但未被行数阈值命中：用更紧凑的预览，别让 SVG 源码独占首屏。
		maxLines = codeBlockSingleLineMax
	}
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	expanded := mgo.NewSignal(false)
	line := float32(math.Round(float64(1.5 * t.FontSize)))
	return mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
		mgo.Dynamic(func() {
			open := expanded.Get()
			mgo.Row().Style(s.Width(s.Fill)).Children(func() {
				mgo.Box().Style(s.Grow(1))
				key := "common.expand_all"
				if open {
					key = "common.collapse"
				}
				ant.Button(a.t(key), ant.ButtonText(), ant.Size(ant.Small), ant.OnClick(func() { expanded.Set(!expanded.Peek()) }))
			})
		})
		mgo.Dynamic(func() {
			if expanded.Get() {
				ant.CodeBlock(text)
				return
			}
			mgo.ScrollView().Style(s.Width(s.Fill), s.Height(t.Space(4)+line*float32(maxLines))).
				Label(a.t("common.result_region")).
				Children(func() { ant.CodeBlock(text) })
		})
	})
}

// clearButton 渲染统一的「清空」按钮：一次清掉传入的输入 / 结果 / 错误信号。
// 页面有额外状态（如最后操作、预览字节）时在自己的回调里一并清理。
func (a *App) clearButton(sigs ...*mgo.Signal[string]) {
	ant.Button(a.t("common.clear"), ant.ButtonText(), ant.OnClick(func() {
		for _, sig := range sigs {
			if sig != nil {
				sig.Set("")
			}
		}
	}))
}

// inlineFieldRow 是“输入框 + 操作按钮”的通用行：桌面端并排，移动端上下堆叠，
// 避免窄屏下输入框被按钮挤到只剩几个字符宽。桌面端输入框占满按钮之外的全部宽度。
func (a *App) inlineFieldRow(t *mgo.Theme, input func(), buttons func()) {
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			input()
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(buttons)
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
		mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0)).Children(input)
		buttons()
	})
}

// fieldStyle 是表单字段容器在桌面端的伸缩样式：多个字段并排时平分整行宽度，
// 单个字段与按钮同排时吃满剩余宽度；移动端统一占满整行。
func (a *App) fieldStyle() s.Attr {
	if a.isMobile() {
		return s.Width(s.Fill)
	}
	return s.Grow(1)
}

// desktopRow 在桌面端启用横向排列，移动端改为纵向堆叠。
func (a *App) stackRow(t *mgo.Theme, row func()) {
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(row)
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.End)).Children(row)
}

// shell 渲染整体外壳：桌面端左侧固定侧栏 + 右侧顶栏与内容；
// 移动端单栏，导航打开时整屏显示侧栏列表。
func (a *App) shell(lang i18n.Lang) {
	bg := ant.Light().BgLayout
	if a.dark.Peek() {
		bg = ant.Dark().BgLayout
	}
	content := func() {
		mgo.DynamicOn(a.selected.Get, func(id string) {
			if fillPages[id] {
				// 铺满页：不套外层 ScrollView，页面自己撑满高度、输入与结果各自在框内滚动。
				a.page(id)
				pendingFocus.page = ""
				return
			}
			mgo.ScrollView().TrackScroll(a.scroll).Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				a.page(id)
				pendingFocus.page = ""
			})
		})
	}
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() {
			mgo.DynamicOn(a.navOpen.Get, func(open bool) {
				if open {
					mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Background(s.Palette.Surface)).Children(func() {
						a.sidebar(lang)
					})
					return
				}
				a.topbar(lang)
				content()
			})
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() {
		a.sidebar(lang)
		mgo.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Background(bg)).Children(func() {
			a.topbar(lang)
			content()
		})
	})
}

// sidebar 是工具导航：桌面端为常驻左栏，移动端为整屏菜单。
func (a *App) sidebar(lang i18n.Lang) {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	tr := func(key string) string { return i18n.T(lang, key) }
	mobile := a.isMobile()
	side := mgo.Column().Style(
		s.Background(s.Palette.Surface),
		s.Padding(t.Space(3)),
		s.Gap(t.Space(2)),
	)
	if mobile {
		side.Style(s.Width(s.Fill))
	} else {
		// 侧栏是导航框架，宽度不应跟随紧凑密度一起缩小：Space(60) 在 Compact 下只剩
		// 180 DIP，「Compose ↔ docker run」等最长工具名会被截断。使用标准密度基准的
		// 主题度量，保持桌面导航宽度稳定（颜色 / 字号 / 间距仍取当前主题）。
		width := ant.Light().Spacing * 60
		side.Style(
			s.Width(width),
			s.Height(s.Fill),
			s.Padding(t.Space(4), t.Space(3)),
			s.BorderWidth(1),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(s.Palette.Border),
		)
	}
	side.Children(func() {
		if mobile {
			mgo.Row().Style(s.Width(s.Fill), s.MinHeight(t.Space(12)), s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
				ant.Button("", ant.ButtonText(), ant.Size(ant.Large), ant.ButtonIcon(ant.Close), ant.AriaLabel(tr("common.close")), ant.OnClick(func() { a.navOpen.Set(false) }))
				ant.Title(tr("common.menu"), ant.H4)
				mgo.Box().Style(s.Grow(1))
			})
		} else {
			ant.Title(tr("common.brand"), ant.H4)
			hintParagraph(tr("common.tagline"), ant.TextSecondary())
		}
		mgo.Divider()
		navList := func() {
			// 右侧留出滚动条宽度：ScrollView 的滚动条浮在内容之上，不留边会压住行尾文字。
			mgo.Column().Style(s.Width(s.Fill), s.Padding(0, t.Space(2), 0, 0)).Children(func() {
				mgo.Dynamic(func() {
					sel := a.selected.Get()
					_ = a.favRev.Get()
					_ = a.navGroupsRev.Get()
					a.navItem(sel, pageHome, tr("common.home_nav"))
					// 侧栏只回答「工具住在哪」：收藏置顶（按收藏顺序），其余按分组可折叠，
					// 默认只展开当前工具所在分组。最近使用只进命令面板排序与首页快捷卡，
					// 不在侧栏重复出现、也不随导航重排；行内 ☆ 移到顶栏的「收藏当前工具」。
					if len(a.favTools) > 0 {
						navGroupLabel(t, tr("common.group_favorites"))
						for _, id := range a.favTools {
							if e, ok := registry.Get(id); ok {
								a.navItem(sel, e.ID, tr(e.NameKey), ant.Star)
							}
						}
					}
					for _, g := range registry.Groups() {
						open := a.navGroupOpen(g, sel)
						a.navGroupHeader(g, tr(g), open)
						if !open {
							continue
						}
						for _, e := range registry.ByGroup(g) {
							a.navItem(sel, e.ID, tr(e.NameKey))
						}
					}
				})
			})
		}
		if mobile {
			navList()
			mgo.Divider()
			mgo.Dynamic(func() {
				a.navItem(a.selected.Get(), pageSettings, tr("common.settings_nav"))
			})
		} else {
			// 桌面端工具较多，导航区独立滚动，避免底部条目被裁掉。
			mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(navList)
			mgo.Divider()
			mgo.Dynamic(func() {
				a.navItem(a.selected.Get(), pageSettings, tr("common.settings_nav"))
			})
		}
		if mobile {
			mgo.Divider()
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.cmd_button_mobile"), ant.Block(), ant.Size(ant.Large), ant.OnClick(func() {
					a.navOpen.Set(false)
					a.pal.Open.Set(true)
				}))
			})
		}
	})
}

func (a *App) navItem(selected, id, label string, icon ...string) {
	t := mgo.Untrack(mgo.Current().Theme)
	opts := []ant.ControlOption{
		ant.Block(),
		ant.OnClick(func() { a.navigate(id) }),
	}
	// 收藏行用矢量星形图标而不是 ★ 字符：字符在真实渲染器的字体回退下不可靠。
	if len(icon) > 0 {
		opts = append(opts, ant.ButtonIcon(icon[0]))
	}
	if selected == id {
		opts = append(opts, ant.Primary())
	} else {
		opts = append(opts, ant.ButtonText())
	}
	if a.isMobile() {
		opts = append(opts, ant.Size(ant.Large))
	}
	// 桌面端导航项文字左对齐，便于快速扫读；移动端保持整行大按钮。
	// 分组内的工具项缩进到分组标题箭头的右侧（父子的起点错开一级）；「总览」没有父级，
	// 与分组标题同一层级。
	btn := ant.Button(label, opts...)
	if id == pageHome {
		btn.Style(s.Justify(s.Start), s.Padding(0, t.Space(3)))
	} else {
		btn.Style(s.Justify(s.Start), s.Padding(0, t.Space(3)), s.Padding(0, 0, 0, t.Space(7)))
	}
}

// navCaptionStyle 是侧栏「父级」标题的排版：小一号、次要色、加粗——与「子级」工具项
// （正常字号、正常文字色、缩进一级）形成 VS Code / 访达边栏那样的层级。
func navCaptionStyle(t *mgo.Theme) s.Attr {
	return s.FontSize(float32(math.Round(float64(0.86 * t.FontSize))))
}

// navGroupLabel 渲染侧栏分组标题（不可折叠的，如「收藏」）。
func navGroupLabel(t *mgo.Theme, label string) {
	mgo.Box().Style(s.Width(s.Fill), s.Padding(t.Space(3), t.Space(2), t.Space(0.5), t.Space(3))).Children(func() {
		hintParagraph(label, ant.TextStrong(), ant.TextSecondary()).Style(navCaptionStyle(t))
	})
}

// navGroupHeader 渲染可折叠分组的标题行：小一号的灰色加粗标题 + 左侧箭头（展开向下、
// 收起向右），整行可点、悬停浅底，分组之间留白；点击切换并持久化。
func (a *App) navGroupHeader(group, label string, open bool) {
	t := mgo.Untrack(mgo.Current().Theme)
	tip := a.t("common.nav_group_collapse", label)
	icon := ant.Down
	if !open {
		tip = a.t("common.nav_group_expand", label)
		icon = ant.Right
	}
	muted := t.TextMuted
	btn := mgo.ButtonBase().Label(tip).
		Style(
			s.Width(s.Fill), s.Justify(s.Start), s.Align(s.Center), s.Gap(t.Space(1)),
			s.Padding(t.Space(1), t.Space(2), t.Space(1), t.Space(3)), s.Radius(t.Radius),
			s.Margin(t.Space(2), 0, 0, 0),
			s.Hover(s.Background(t.SurfaceHover)),
		)
	if a.isMobile() {
		// 触屏整屏菜单的折叠行是主入口，至少与 40 DIP 的导航项同高。
		btn.Style(s.MinHeight(ant.Light().Spacing*10), s.Justify(s.Start))
	}
	btn.OnClick(func() { a.toggleNavGroup(group) })
	btn.Children(func() {
		ant.Icon(icon, ant.IconSizeDIP(t.Space(3)), ant.IconColor(muted))
		ant.Paragraph(label, ant.TextStrong()).Style(navCaptionStyle(t), s.TextColor(muted))
	})
}

// favoriteToggle 在顶栏渲染「收藏当前工具」的星形图标按钮（浏览器地址栏星标同款）：
// 用 ant.Star 矢量图标而不是 ★ / ☆ 字符——字符在不同字体回退下不可靠（实机曾显示成
// 应用图标）；已收藏为主色实心，未收藏为文字按钮。侧栏行内星标已移除，这里是收藏的
// 界面入口（另一处是命令面板的「收藏当前工具」）。首页 / 设置页不是工具，不显示。
func (a *App) favoriteToggle() {
	mgo.Dynamic(func() {
		sel := a.selected.Get()
		_ = a.favRev.Get()
		e, ok := registry.Get(sel)
		if !ok {
			return
		}
		tipKey := "common.fav_add_tip"
		opts := []ant.ControlOption{ant.ButtonIcon(ant.Star), ant.OnClick(func() { a.toggleFavorite(e.ID) })}
		if a.isFavorite(e.ID) {
			tipKey = "common.fav_remove_tip"
			opts = append(opts, ant.Primary())
		} else {
			opts = append(opts, ant.ButtonText())
		}
		tip := a.t(tipKey) + " " + a.t(e.NameKey)
		opts = append(opts, ant.AriaLabel(tip))
		if a.isMobile() {
			opts = append(opts, ant.Size(ant.Large))
			ant.Button("", opts...)
			return
		}
		ant.Tooltip(tip, func() { ant.Button("", opts...) })
	})
}

// topbar 是顶部栏，只放每页都要用的四个控件：收藏当前工具、命令面板、语言、主题；
// 密度与版本在设置页。移动端为菜单、品牌、收藏、语言 / 主题。
func (a *App) topbar(lang i18n.Lang) {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	tr := func(key string) string { return i18n.T(lang, key) }
	mobile := a.isMobile()
	row := mgo.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Wrap(true),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	)
	if mobile {
		row.Style(s.MinHeight(t.Space(12)), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1)))
	} else {
		row.Style(s.Padding(t.Space(2), t.Space(6)), s.Gap(t.Space(2)))
	}
	row.Children(func() {
		fieldBg := ant.Light().BgLayout
		if a.dark.Peek() {
			fieldBg = ant.Dark().BgLayout
		}
		if mobile {
			ant.Button("", ant.ButtonText(), ant.Size(ant.Large), ant.ButtonIcon(ant.Menu), ant.AriaLabel(tr("common.menu")), ant.OnClick(func() { a.navOpen.Set(true) }))
			ant.Title(tr("common.brand"), ant.H4)
		}
		mgo.Box().Style(s.Grow(1))
		a.favoriteToggle()
		if mobile {
			langLabel := tr("common.lang_short_en")
			if lang == i18n.En {
				langLabel = tr("common.lang_short_zh")
			}
			ant.Button(langLabel, ant.ButtonText(), ant.Size(ant.Large), ant.AriaLabel(tr("common.lang_switch_aria")), ant.OnClick(a.toggleLanguage))
			themeLabel := tr("common.theme_short_dark")
			if a.dark.Peek() {
				themeLabel = tr("common.theme_short_light")
			}
			ant.Button(themeLabel, ant.ButtonText(), ant.Size(ant.Large), ant.AriaLabel(tr("common.theme_aria")), ant.OnClick(a.toggleTheme))
			return
		}
		// 命令面板入口做成「搜索框」的观感：放大镜图标 + 浅色胶囊底，一眼知道点它是在搜索。
		ant.Button(tr("common.cmd_button"), ant.ButtonText(), ant.ButtonIcon(ant.Search), ant.OnClick(func() {
			a.pal.Open.Set(true)
		})).Style(s.Background(fieldBg), s.Radius(t.Space(4)), s.Padding(0, t.Space(3)))
		// 语言切换按钮显示目标语言自身的名称
		other := i18n.En
		if lang == i18n.En {
			other = i18n.ZhHans
		}
		ant.Button(i18n.Autonym(other), ant.ButtonText(), ant.AriaLabel(tr("common.lang_switch_aria")), ant.OnClick(a.toggleLanguage))
		label := tr("common.theme_to_dark")
		if a.dark.Peek() {
			label = tr("common.theme_to_light")
		}
		ant.Button(label, ant.ButtonText(), ant.AriaLabel(tr("common.theme_aria")), ant.OnClick(a.toggleTheme))
	})
}

// uiButtonBaseRow 把一行的构建函数包进可点击容器（mgo.ButtonBase），整行
// 响应点击并带按钮的角色、焦点与文本命名（Docker 搜索结果行使用）。
func uiButtonBaseRow(build func(), onClick func()) {
	mgo.ButtonBase().Style(s.Width(s.Fill)).OnClick(onClick).Children(build)
}

// hintParagraph 渲染工具页的辅助说明 / 状态文字。ant.TextSecondary() 用的是
// colorTextDescription（黑/白 45% 透明度），亮色白底对比度约 3.3:1，低于正文 AA
// 所需的 4.5:1；这里改用主题的次要文字 token（约 65% 不透明度，白底约 6.8:1）。
// 调用方原本的排版选项（加粗、字号等）照常生效。
func hintParagraph(text string, opts ...ant.TypographyOption) mgo.Element {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	return ant.Paragraph(text, opts...).Style(s.TextColor(t.TextMuted))
}

// liveHintParagraph / liveStatusParagraph / liveHintErrorParagraph 给不是通过
// Alert / Spinner 展示的异步进度、准备状态和错误文字加 live region。GitHub 测速 /
// hosts 拉取、OCR 安装进度与钉图文字识别都直接显示普通段落，读屏需要靠这些角色
// 才能听到状态从「进行中」变为完成或失败。
func liveHintParagraph(text string, opts ...ant.TypographyOption) mgo.Element {
	return hintParagraph(text, opts...).Role(mgo.RoleStatus)
}

func liveStatusParagraph(text string, opts ...ant.TypographyOption) mgo.Element {
	return ant.Paragraph(text, opts...).Role(mgo.RoleStatus)
}

func liveHintErrorParagraph(text string, opts ...ant.TypographyOption) mgo.Element {
	return hintParagraph(text, opts...).Role(mgo.RoleAlert)
}

// liveAlert / liveSpinner 给异步状态与结果提示加上 live region：MyGo 会把
// RoleStatus 的变化播报给读屏（错误由 errorAlert 用 RoleAlert 立即播报），
// ant 的 Alert / Spinner 自身不带这个角色。
func liveAlert(title string, opts ...ant.AlertOption) mgo.Element {
	return ant.Alert(title, opts...).Role(mgo.RoleStatus)
}

func liveSpinner(opts ...ant.SpinnerOption) mgo.Element {
	return ant.Spinner(opts...).Role(mgo.RoleStatus)
}
