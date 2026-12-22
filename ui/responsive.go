package ui

import (
	"math"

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

// pageColumn 是页面内容列：移动端收紧内边距与间距，把宽度留给内容。
func (a *App) pageColumn(t *mgo.Theme) mgo.Element {
	if a.isMobile() {
		return mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Gap(t.Space(3)))
	}
	return mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(6)), s.Gap(t.Space(4)))
}

// textArea 渲染固定高度的多行输入：高度按行数一次定死，内容超出后在框内滚动。
// ant.TextAreaRows 只给外层 MinHeight，内层 ui.TextArea 没有上界时会按段落数长高，
// 粘一大段文本就把页面撑到数屏、结果被推到视口外。高度沿用 ant 的
// Space(2) + 1.7rem × 行数 公式（与原 MinHeight 一致，不会跳动）；
// 内层以 Stretch 撑满外层高度，点击多行输入框下方空白区域也能聚焦。
func textArea(sig *mgo.Signal[string], rows int, opts ...ant.ControlOption) mgo.Element {
	if rows < 2 {
		rows = 2
	}
	t := mgo.Untrack(mgo.Current().Theme)
	h := t.Space(2) + float32(rows)*float32(math.Round(float64(1.7*t.FontSize)))
	opts = append(opts, ant.TextAreaRows(rows))
	return ant.TextArea(sig, opts...).Style(s.Align(s.Stretch), s.Height(h))
}

// codeBlock 渲染代码块（长文本由文本排版在窄屏自动折行）。
func (a *App) codeBlock(text string) mgo.Element {
	return ant.CodeBlock(text)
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
		mgo.ScrollView().TrackScroll(a.scroll).Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			mgo.DynamicOn(a.selected.Get, func(id string) {
				a.page(id)
			})
		})
	}
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() {
			mgo.DynamicOn(a.navOpen.Get, func(open bool) {
				if open {
					mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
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
		side.Style(
			s.Width(t.Space(60)),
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
				ant.Button("✕", ant.ButtonText(), ant.Size(ant.Large), ant.AriaLabel(tr("common.close")), ant.OnClick(func() { a.navOpen.Set(false) }))
				ant.Title(tr("common.menu"), ant.H4)
				mgo.Box().Style(s.Grow(1))
				ant.Tag("v" + a.Version)
			})
		} else {
			ant.Title(tr("common.brand"), ant.H4)
			ant.Paragraph(tr("common.tagline"), ant.TextSecondary())
		}
		mgo.Divider()
		navList := func() {
			// 右侧留出滚动条宽度：ScrollView 的滚动条浮在内容之上，
			// 不留边的话行尾的 ★ 会压在滚动条下面点不到。
			mgo.Column().Style(s.Width(s.Fill), s.Padding(0, t.Space(2), 0, 0)).Children(func() {
				mgo.Dynamic(func() {
					sel := a.selected.Get()
					_ = a.favRev.Get()
					_ = a.recentRev.Get()
					a.navItem(sel, pageHome, tr("common.home_nav"))
					// 收藏与最近使用置顶：收藏按收藏顺序，最近使用去掉已收藏的避免重复。
					if len(a.favTools) > 0 {
						navGroupLabel(t, tr("common.group_favorites"))
						for _, id := range a.favTools {
							if e, ok := registry.Get(id); ok {
								a.navToolRow(sel, e.ID, tr(e.NameKey))
							}
						}
					}
					if recent := recentWithoutFavorites(a.recentTools, a.favTools); len(recent) > 0 {
						navGroupLabel(t, tr("common.group_recent"))
						for _, id := range recent {
							if e, ok := registry.Get(id); ok {
								a.navToolRow(sel, e.ID, tr(e.NameKey))
							}
						}
					}
					for _, g := range registry.Groups() {
						// 分组标题上方留出间距，便于快速扫读。
						navGroupLabel(t, tr(g))
						for _, e := range registry.ByGroup(g) {
							a.navToolRow(sel, e.ID, tr(e.NameKey))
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
				ant.Button(tr("common.cmd_button"), ant.OnClick(func() {
					a.navOpen.Set(false)
					a.pal.Open.Set(true)
				}))
				densityLabel := tr("common.density_comfortable")
				if a.compact.Peek() {
					densityLabel = tr("common.density_compact")
				}
				ant.Button(densityLabel, ant.AriaLabel(tr("common.density_aria")), ant.OnClick(a.toggleDensity))
			})
		}
	})
}

func (a *App) navItem(selected, id, label string) {
	t := mgo.Untrack(mgo.Current().Theme)
	opts := []ant.ControlOption{
		ant.Block(),
		ant.OnClick(func() { a.navigate(id) }),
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
	btn := ant.Button(label, opts...)
	if a.isMobile() {
		btn.Style(s.Justify(s.Center))
	} else {
		btn.Style(s.Justify(s.Start), s.Padding(0, t.Space(3)))
	}
}

// navGroupLabel 渲染侧栏分组标题。
func navGroupLabel(t *mgo.Theme, label string) {
	mgo.Box().Style(s.Width(s.Fill), s.Padding(t.Space(2), 0, t.Space(0.5), 0)).Children(func() {
		ant.Paragraph(label, ant.TextStrong())
	})
}

// navToolRow 渲染一行工具导航：主按钮占满剩余宽度，右侧 ★ / ☆ 一键收藏。
func (a *App) navToolRow(selected, id, label string) {
	t := mgo.Untrack(mgo.Current().Theme)
	row := mgo.Row().Style(s.Width(s.Fill), s.Gap(1), s.Align(s.Center))
	row.Children(func() {
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			a.navItem(selected, id, label)
		})
		star := "☆"
		tipKey := "common.fav_add_tip"
		if a.isFavorite(id) {
			star = "★"
			tipKey = "common.fav_remove_tip"
		}
		tip := a.t(tipKey)
		ant.Tooltip(tip+" "+label, func() {
			btn := ant.Button(star, ant.ButtonText(), ant.Size(ant.Small),
				ant.AriaLabel(tip+" "+label),
				ant.OnClick(func() { a.toggleFavorite(id) }))
			if !a.isMobile() {
				btn.Style(s.Padding(0, t.Space(1)))
			}
		})
	})
}

// topbar 是顶部栏：桌面端显示标语与全部开关，移动端显示菜单、品牌与语言/主题切换。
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
		if mobile {
			ant.Button("☰", ant.ButtonText(), ant.Size(ant.Large), ant.AriaLabel(tr("common.menu")), ant.OnClick(func() { a.navOpen.Set(true) }))
			ant.Title(tr("common.brand"), ant.H4)
		} else {
			ant.Paragraph(tr("common.slogan"), ant.TextSecondary())
		}
		mgo.Box().Style(s.Grow(1))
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
		ant.Button(tr("common.cmd_button"), ant.ButtonText(), ant.OnClick(func() {
			a.pal.Open.Set(true)
		}))
		// 语言切换按钮显示目标语言自身的名称
		other := i18n.En
		if lang == i18n.En {
			other = i18n.ZhHans
		}
		ant.Button(i18n.Autonym(other), ant.ButtonText(), ant.AriaLabel(tr("common.lang_switch_aria")), ant.OnClick(a.toggleLanguage))
		densityLabel := tr("common.density_comfortable")
		if a.compact.Peek() {
			densityLabel = tr("common.density_compact")
		}
		ant.Button(densityLabel, ant.ButtonText(), ant.AriaLabel(tr("common.density_aria")), ant.OnClick(a.toggleDensity))
		label := tr("common.theme_to_dark")
		if a.dark.Peek() {
			label = tr("common.theme_to_light")
		}
		ant.Button(label, ant.ButtonText(), ant.AriaLabel(tr("common.theme_aria")), ant.OnClick(a.toggleTheme))
		ant.Tag("v" + a.Version)
	})
}
